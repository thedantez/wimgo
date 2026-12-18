# WimGo

minimalist, keyboard driven web browser written in Go using WebKit & CGO

![Status](https://img.shields.io/badge/status-alpha-orange)
![Go](https://img.shields.io/badge/go-1.22+-blue)
![Platform](https://img.shields.io/badge/platform-linux-lightgrey)

# commands
| command | action |
| :---: | :---: |
| `:q`/`:quit` | close window |
| `:o`/`:open` | open url |
| `:open -t` | open url in new tab |
| `:r`/`:reload` | reload site (like like soft reload: use unchanged data from cache)
| `:r!`/`:reload!` | hard reload site (full reload site) |
| `:b`/`:back` | go back history |
| `:f`/`:forward` | go forward history |
| `:set <key> <val>` | change configuration setting |
| `:config-save` | save current configuration to `~/.config/wimgo/config` |
| `:config-load` | load configuration from `~/.config/wimgo/config` |
| `:stop` | stop loading page |
| `:bind <key> <cmd>` | bind `<key>` as action `<cmd>` |
| `:unbind <key>` | unbind `<key>` |
| `:bind-default`/`:reset-default` | reset to default factory mapping |
| `:history` | show history (limit: 100 previous pages) |
| `:print` | print current page |
| `:cd`/`:clear-downloads` | clear downloads bar (clear top bar) |
| `:vs`/`:view-source` | view page's html code |

# configuration
wimgo uses a plain text command-driven configuration file located at `~/.config/wimgo/config` (creating in first start)
```wimgo
# example wimgo configuration file
set homePage https://google.com
set searchEngine https://google.com/search?q=
set scrollStep 100
bind j scroll_down
bind k scroll_up
```
| command | variable | value | example (& default values) |
| :---: | :---: | :---: | :---: |
| `set` | `homePage` | string | `https://google.com` |
| `set` | `searchEngine` | string | `https://google.com/search?q=` |
| `set` | `scrollStep` | integer | 100 |
| `set` | `chordTimeout` | integer | 1200 |
| `set` | `webgl` | bool | true |
| `set` | `proxy <ip:port> <optional exceptions separated by commas(like url,url,url)>` | string, string | `127.0.0.1:9999` / `127.0.0.1:9999 google.com` |
| `bind` | `<key> <value>`| string, string | `h history_back` |

All variables (w/out bindings) can be used via:
- lowerCamelCase (like `homePage`)
- snake_case     (like `home_page`)
- lowerflatcase  (like `homepage`)

# default keybindings & actions
 (u can't change keybind by configuration if cmd == -)
| key    | cmd           | action |
| :---:  | :---:         | :---: |
| `j` | `scroll_down` | scroll down |
| `k` | `scroll_up`   | scroll up |
| `h` | `scroll_left`   | scroll up |
| `l` | `scroll_right`   | scroll up |
| `gg` | `scroll_top`  | go to page's top |
| `G` | `scroll_bottom` | go to page's bottom |
| `H` | `history_back` | go back/forward history |
| `L` | `history_forward` | go back/forward history |
| `r` | `soft_reload` | reload site (like soft reload: use unchanged data from cache) |
| `R` | `hard_reload` | hard reload site (full reload site) |
| `-` | `zoom_out` | zoom out |
| `+` | `zoom_in` | zoom in |
| `=` | `reset_zoom` | reset zoom |
| `f` | `hints` | show hints |
| `F` | `hints_new_tab` | show hints & open in new tab |
| `J` | `tab_next` | goto next tab (goto right) |
| `K` | `tab_prev` | goto previous tab (goto left) |
| `d` | `tab_close` | close active tab |
| `cd` | `clear_downloads` | clear downloads bar |
| `go` | `go` | open command prompt w/ `:open <current uri>` |
| `gO` | `gO` | open command prompt w/ `:open -t <current uri>` |
| `n` | `search_next` | next in search mode |
| `N` | `search_prev` | previous in search mode |
| `yy` | `yank` | yank current uri/url |
| `yf` | `hints_yank` | yank url in hints mode |
| `o` | - | open command prompt w/ `:open` |
| `;` | - | open clean command prompt |
| `i` | - | switch to Insert mode |
| `v` | - | switch to Visual mode (now not work) |
| `x` | - | switch to Passthrough mode (exit by shift + escape) |
| `/` | - | switch to Search mode |
| `?` | - | switch to Backwards Search mode |
| `esc` | - | return to Normal mode / close command prompt |
| `g<num>` | - | go to `<num>` tab (if it exists) |
| `<num><key>` | - | make `<num>` times `<key>` (like `2j`) |

# internal urls
it's like `chrome://flags`
after `:open ` u can write:
| url | mean |
| :---: | :---: |
| `wimgo://history` | history opened tabs |
| `file://<path>` | open file/dir in wimgo |
| `<path/to/file/or/dir>` | open file/dir in wimgo |

# installing (building from source)
## dependencies
make sure u've GTK3 & WebKitGTK installed:

**arch-based**
```bash
sudo pacman -S base-devel go gtk3 webkit2gtk-4.1 # or u can use yay

# optional: GStreamer
sudo pacman -S gst-plugins-good gst-plugins-bad gst-plugins-ugly gst-libav
```

**debian-based**
```bash
sudo apt install build-essential golang libgtk-3-dev libwebkit2gtk-4.1-dev

# optional: GStreamer
sudo apt install gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly gstreamer1.0-libav
```

## building & running
```bash
git clone https://github.com/thedantez/wimgo.git
cd wimgo

# for build binary file for ur system
go build . && ./wimgo
```

# flags
| flag | mean |
| :---: | :---: |
| `--no-cookies` | run w/out cookies |
| `--cookies` | run w/ another dir for cookies |

# roadmap
[x] WebKitGTK window w/ CGO bridge

[x] FSM keyboard navigation

[x] command prompt (`:open`, `:quit`, `:set`, `:bind`)

[x] smart search handling

[x] configuration file support

[ ] gRPC bridge & core daemon separation

[x] tab & session management
