#include "callbacks.h"
#include "_cgo_export.h"

static WebKitWebContext *global_context = NULL;
static WebKitNetworkSession *global_session = NULL;

static GMainLoop *main_loop = NULL;

void app_init(void) { gtk_init(); }

void app_run(void) {
    main_loop = g_main_loop_new(NULL, FALSE);
    g_main_loop_run(main_loop);
}

void app_quit(void) {
    if (main_loop != NULL) g_main_loop_quit(main_loop);
}

static void on_window_destroy(GtkWidget *widget, gpointer user_data) {
    app_quit();
}

static gboolean on_key_pressed(GtkEventControllerKey *ctrl,
                               guint keyval, guint keycode,
                               GdkModifierType state, gpointer user_data) {
    return HandleKeyPress(keyval, state);
}

static gboolean on_window_tick(GtkWidget *widget,
                               GdkFrameClock *clock,
                               gpointer user_data) {
    static int last_width = -1;
    int w = gtk_widget_get_width(widget);
    if (w != last_width) {
        last_width = w;
        TriggerUpdateTabBar();
    }
    return G_SOURCE_CONTINUE;
}

void setup_window(GtkWidget *window) {
    GtkEventController *keys = gtk_event_controller_key_new();
    gtk_event_controller_set_propagation_phase(keys, GTK_PHASE_CAPTURE);
    g_signal_connect(keys, "key-pressed", G_CALLBACK(on_key_pressed), NULL);
    gtk_widget_add_controller(window, keys);

    gtk_widget_add_tick_callback(window, on_window_tick, NULL, NULL);
    g_signal_connect(window, "destroy", G_CALLBACK(on_window_destroy), NULL);
}


void init_global_context(const char *data_dir,
                         const char *cache_dir,
                         gboolean ephemeral) {
    if (global_context != NULL) {
        return;
    }

    // manipulating memory
    WebKitMemoryPressureSettings *mem_settings = webkit_memory_pressure_settings_new();
    webkit_memory_pressure_settings_set_memory_limit(mem_settings, 1536); // limit 1GiB to web interface
    webkit_memory_pressure_settings_set_strict_threshold(mem_settings, 0.75);      // agressive cleaning from 75%
    webkit_memory_pressure_settings_set_conservative_threshold(mem_settings, 0.5); // start cleaning from 50%
    webkit_memory_pressure_settings_set_poll_interval(mem_settings, 5);          // check every 5 seconds
    webkit_network_session_set_memory_pressure_settings(mem_settings);

    if (ephemeral) {
        global_session = webkit_network_session_new_ephemeral();
    } else {
        global_session = webkit_network_session_new(data_dir, cache_dir);
        WebKitCookieManager *cookie_mgr = webkit_network_session_get_cookie_manager(global_session);
        gchar *cookie_file = g_build_filename(data_dir, "cookie.db", NULL);
        webkit_cookie_manager_set_persistent_storage(
                cookie_mgr,
                cookie_file,
                WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE
                );
        webkit_cookie_manager_set_accept_policy(
                cookie_mgr,
                WEBKIT_COOKIE_POLICY_ACCEPT_ALWAYS
                );
        g_free(cookie_file);
    }

    global_context = WEBKIT_WEB_CONTEXT(g_object_new(WEBKIT_TYPE_WEB_CONTEXT,
                "memory-pressure-settings", mem_settings,
                NULL));
    webkit_memory_pressure_settings_free(mem_settings);

    // cache model
    webkit_web_context_set_cache_model(global_context,
                                       WEBKIT_CACHE_MODEL_DOCUMENT_VIEWER);

    g_signal_connect(global_session,    // for download dialog (moved to NetworkSession)
                    "download-started",
                    G_CALLBACK(on_download_started),
                    NULL);
}

WebKitWebView* create_custom_webview() {
    if (global_context == NULL) {
        return WEBKIT_WEB_VIEW(webkit_web_view_new());
    }
    return WEBKIT_WEB_VIEW(g_object_new(WEBKIT_TYPE_WEB_VIEW,
                "web-context",      global_context,
                "network-session",  global_session,
                NULL));
}

// code for download
struct label_update_data {
	GtkLabel *label;
	GtkWidget *widget;
	char *text;
	int show;
};

static gboolean update_label_idle(gpointer user_data) {
	struct label_update_data *data = (struct label_update_data *)user_data;
	if (data->show) {
		gtk_widget_set_visible(data->widget, TRUE);
		gtk_label_set_text(data->label, data->text);
	} else {
		gtk_widget_set_visible(data->widget, FALSE);
	}
	free(data->text);
	free(data);
	return FALSE;
}

void schedule_label_update(GtkWidget *widget, const char *text, int show) {
	struct label_update_data *data = malloc(sizeof(struct label_update_data));
	data->widget = widget;
	data->label = GTK_LABEL(widget);
	data->text = strdup(text);
	data->show = show;
	g_idle_add(update_label_idle, data);
}

gboolean on_load_failed(WebKitWebView *web_view,
                        WebKitLoadEvent load_event,
                        gchar *failing_uri,
                        GError *error,
                        gpointer user_data) {
	g_print("[WebKit Error] URI: %s | Error: %s\n", failing_uri, error->message);
    UpdateTabState(web_view, NULL, 0, 1);
	return FALSE;
}

void on_load_changed(WebKitWebView *web_view,
                     WebKitLoadEvent load_event,
                     gpointer user_data) {
	if (load_event == WEBKIT_LOAD_FINISHED) {
		g_print("[WebKit] Page load finished: %s\n", webkit_web_view_get_uri(web_view));
        UpdateTabState(web_view, (char*)webkit_web_view_get_title(web_view), 1, 0);
	}
}

void on_notify_progress(WebKitWebView *web_view,
                        GParamSpec *pspec,
                        gpointer user_data) {
	double progress = webkit_web_view_get_estimated_load_progress(web_view);
	UpdateLoadProgress(progress);
}

void on_notify_title(WebKitWebView *web_view, GParamSpec *pspec, gpointer user_data) {
    const gchar *title = webkit_web_view_get_title(web_view);
    if (title == NULL) return;
    if (title && !g_str_has_prefix(title, "__wimgo_hint_")) {
        UpdateTabState(web_view, (char*)title, 0, 0);
    }
}

void on_cmd_activate(GtkEntry *entry,
                     gpointer user_data) {
    const gchar *text = gtk_editable_get_text(GTK_EDITABLE(entry));
    if (text != NULL) {
        HandleCmdActivate((char *)text);
    }
}

void enable_dark_theme(void) {
    GtkSettings *settings = gtk_settings_get_default();
    if (settings != NULL) {
        g_object_set(settings, "gtk-application-prefer-dark-theme", TRUE, NULL);
    }
}

void set_webview_webgl(WebKitWebView *web_view, gboolean flag) {
    if (!web_view) return;
    WebKitSettings *settings = webkit_web_view_get_settings(web_view);
    if (settings != NULL) {
        webkit_settings_set_enable_webgl(settings, flag);
    }
}

void apply_webview_dark_mode(WebKitWebView *web_view) {     // 0 =no_preference, 1=light, 2=dark
    WebKitSettings *settings = webkit_web_view_get_settings(web_view);
    if (settings != NULL) {
        if (g_object_class_find_property(G_OBJECT_GET_CLASS(settings), "color-scheme")) {
            g_object_set(G_OBJECT(settings), "color-scheme", 2, NULL);
        }
        webkit_settings_set_enable_media_stream(settings, TRUE);
        webkit_settings_set_enable_mediasource(settings, TRUE);
        // for work w/ files
        webkit_settings_set_allow_file_access_from_file_urls(settings, TRUE);
        webkit_settings_set_allow_universal_access_from_file_urls(settings, TRUE);
    }

    GdkRGBA bg_color;
    gdk_rgba_parse(&bg_color, "#000000");
    webkit_web_view_set_background_color(web_view, &bg_color);
}

void inject_js(WebKitWebView *web_view, const char *js_code) {
    WebKitUserContentManager *manager = webkit_web_view_get_user_content_manager(web_view);
    if (!manager) return;

    WebKitUserScript *script = webkit_user_script_new(
            js_code,
            WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,   // or WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES
            WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_END,
            NULL,
            NULL
            );
    webkit_user_content_manager_add_script(manager, script);
    webkit_user_script_unref(script);
}

void print_page(WebKitWebView *web_view) {
    WebKitPrintOperation *op = webkit_print_operation_new(web_view);
    webkit_print_operation_run_dialog(op, NULL);
    g_object_unref(op);
}

extern void HandleDownloadRequest(char* url, char* suggested_filename);

static gboolean cancel_download_idle(gpointer data) {
    WebKitDownload *dl = WEBKIT_DOWNLOAD(data);
    webkit_download_cancel(dl);
    g_object_unref(dl);
    return FALSE;
}

WebKitWebView* on_create_webview(WebKitWebView *web_view,
                                 WebKitNavigationAction *navigation_action,
                                 gpointer user_data) {
    WebKitURIRequest *req = webkit_navigation_action_get_request(navigation_action);
    const gchar *uri = webkit_uri_request_get_uri(req);
    if (uri != NULL && strlen(uri) > 0) {
        OpenNewTabFromC((char*)uri);
    }
    return NULL;
}

void on_download_started(WebKitNetworkSession *session,
                         WebKitDownload *download,
                         gpointer user_data) {
    WebKitURIRequest *req= webkit_download_get_request(download);
    const gchar *uri = webkit_uri_request_get_uri(req);

    if (uri != NULL) {
        HandleDownloadRequest((char*)uri, (char*)"");
    }

    g_object_ref(download);
    g_idle_add(cancel_download_idle, download);
}

void set_context_proxy(const char *proxy_uri, const char *ignore_hosts) {
    if (global_session == NULL) return;

    if (proxy_uri == NULL || strlen(proxy_uri) == 0) {
        webkit_network_session_set_proxy_settings(
                global_session,
                WEBKIT_NETWORK_PROXY_MODE_DEFAULT,
                NULL
                );
        return;
    }

    gchar **ignore_array = NULL;
    if (ignore_hosts != NULL && strlen(ignore_hosts) > 0) {
        ignore_array = g_strsplit(ignore_hosts, ",", -1);
    }

    WebKitNetworkProxySettings *settings = webkit_network_proxy_settings_new(
            proxy_uri,
            (const char * const *)ignore_array
            );

    webkit_network_session_set_proxy_settings(
            global_session,
            WEBKIT_NETWORK_PROXY_MODE_CUSTOM,
            settings
            );

    webkit_network_proxy_settings_free(settings);
    if (ignore_array != NULL) {
        g_strfreev(ignore_array);
    }
}

// funcs for search
void search_text(WebKitWebView *web_view, const char *text, gboolean backwards) {
    if (!web_view || !text) return;
    WebKitFindController *fc = webkit_web_view_get_find_controller(web_view);
    guint32 options = WEBKIT_FIND_OPTIONS_CASE_INSENSITIVE | WEBKIT_FIND_OPTIONS_WRAP_AROUND;
    if (backwards) {
        options |= WEBKIT_FIND_OPTIONS_BACKWARDS;
    }
    webkit_find_controller_search(fc, text, options, G_MAXUINT);
}

void search_next(WebKitWebView *web_view) {
    if (!web_view) return;
    webkit_find_controller_search_next(webkit_web_view_get_find_controller(web_view));
}

void search_prev(WebKitWebView *web_view) {
    if (!web_view) return;
    webkit_find_controller_search_previous(webkit_web_view_get_find_controller(web_view));
}

void search_clear(WebKitWebView *web_view) {
    if (!web_view) return;
    webkit_find_controller_search_finish(webkit_web_view_get_find_controller(web_view));
}

// funcs for yank
void copy_to_clipboard(const char *text) {
    GdkClipboard *cb = gdk_display_get_clipboard(gdk_display_get_default());
    gdk_clipboard_set_text(cb, text);
}

// func for hints
extern void OnHintsFetched(char *json_str);

static void on_hints_evaluated(GObject *source_object, GAsyncResult *res, gpointer user_data) {
    GError *error = NULL;
    JSCValue *value = webkit_web_view_evaluate_javascript_finish(
            WEBKIT_WEB_VIEW(source_object), res, &error
            );

    if (error != NULL) {
        g_warning("hints JS evaluation failed: %s", error->message);
        g_error_free(error);
        OnHintsFetched((char*)"[]");
        return;
    }

    if (value != NULL && jsc_value_is_string(value)) {
        gchar *str = jsc_value_to_string(value);
        OnHintsFetched(str);
        g_free(str);
    } else {
        OnHintsFetched((char*)"[]");
    }

    if (value != NULL) {
        g_object_unref(value);
    }
}

void fetch_page_hints(WebKitWebView *web_view, const char *js_code) {
    if (!web_view || !js_code) return;
    webkit_web_view_evaluate_javascript(
            web_view,
            js_code,
            -1,
            NULL,
            NULL,
            NULL,
            on_hints_evaluated,
            NULL
            );
}

extern void DrainUIQueue(void);

static gboolean ui_queue_idle(gpointer data) {
    DrainUIQueue();
    return G_SOURCE_REMOVE;
}

void schedule_ui_queue(void) {
    g_idle_add(ui_queue_idle, NULL);
}

void run_js(WebKitWebView *web_view, const char *js_code) {
    if (!web_view || !js_code) return;
    webkit_web_view_evaluate_javascript(web_view, js_code, -1, NULL, NULL, NULL, NULL, NULL);
}
