# Demo setup: set scrape.keywords to "data engineer" in the demo profile, serve fictional search results through a local browser fixture, and use a local application form.
# Recording environment: DOCKER_AGENT_AUTO_UPDATE=false on the host and in the demo sandbox (sbx exec --env DOCKER_AGENT_AUTO_UPDATE=false).
Output r1r-terminal.mp4
Set Shell zsh
Set Width 1280
Set Height 680
Set FontSize 24
Set Padding 28
Set TypingSpeed 65ms
Set Framerate 24
Set Theme { "name": "Midnight", "background": "#000000", "foreground": "#edf2ff", "cursor": "#76e5ed", "selection": "#375477", "black": "#000000", "brightBlack": "#a7b8d1", "red": "#ff929d", "green": "#88e8b3", "yellow": "#ffdc91", "blue": "#90baff", "magenta": "#cfb0ff", "cyan": "#76e5ed", "white": "#edf2ff", "brightRed": "#ffabb4", "brightGreen": "#a4f6ca", "brightYellow": "#ffeab5", "brightBlue": "#b2ceff", "brightMagenta": "#e1caff", "brightCyan": "#a6f5f8", "brightWhite": "#ffffff" }
Hide
Type "PROMPT='%B%F{cyan}demo ❯%f%b '"
Enter
Type@2ms "paint_r1r() { region_highlight=(); [[ $BUFFER == r1r || $BUFFER == 'r1r '* ]] && region_highlight+=('0 3 fg=green,bold'); return 0; }"
Enter
Type@2ms "autoload -Uz add-zle-hook-widget; add-zle-hook-widget line-pre-redraw paint_r1r; add-zle-hook-widget line-finish paint_r1r; clear"
Enter
Sleep 500ms
Show
Type "r1r scrape"
Enter
Wait+Screen /ydvkgny/
Sleep 3s
Type "r1r tailor 3li0pca"
Enter
Wait+Screen@60s /Waiting for user confirmation/
Sleep 1s
Hide
Wait+Screen@3m /Tailored resume and cover letter saved/
Show
Sleep 2s
Type "r1r apply --id 3li0pca"
Enter
Wait+Screen@2m /Filling application/
Sleep 1.5s
Hide
Wait+Screen@6m /Request changes/
Show
Sleep 1.5s
Down
Sleep 700ms
Down
Wait+Screen /> Submit application/
Sleep 1.5s
Enter
Wait+Screen /Submitting application/
Sleep 1.5s
Hide
Wait+Screen@5m /Application submitted successfully/
Show
Sleep 4s
