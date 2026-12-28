(function () {
    "use strict";

    // Text file extensions that support clipboard copy
    var TEXT_EXTENSIONS = [
        ".txt", ".tsv", ".csv", ".log", ".md", ".yaml", ".yml",
        ".toml", ".json", ".xml", ".html", ".css", ".js"
    ];

    // Image extensions displayed with <img>
    var IMAGE_EXTENSIONS = [".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".eps"];

    function getExtension(path) {
        var dot = path.lastIndexOf(".");
        if (dot === -1) return "";
        return path.substring(dot).toLowerCase();
    }

    function isTextFile(path) {
        return TEXT_EXTENSIONS.indexOf(getExtension(path)) !== -1;
    }

    function isImageFile(path) {
        return IMAGE_EXTENSIONS.indexOf(getExtension(path)) !== -1;
    }

    function isPDF(path) {
        return getExtension(path) === ".pdf";
    }

    function isEPS(path) {
        return getExtension(path) === ".eps";
    }

    function isCSV(path) {
        var ext = getExtension(path);
        return ext === ".csv" || ext === ".tsv";
    }

    // ---- Grid Snap ----
    var GRID_SIZE = 50;
    var gridSnapEnabled = true;

    function snap(value) {
        if (!gridSnapEnabled) return value;
        return Math.round(value / GRID_SIZE) * GRID_SIZE;
    }

    // ---- Font Management ----
    var FONT_FAMILIES = {
        "Fira Code": '"Fira Code"',
        "Ubuntu Mono": '"Ubuntu Mono"',
        "Victor Mono": '"Victor Mono"'
    };

    var FONT_FACE_CSS = [
        '@font-face { font-family: "Fira Code"; src: url("/assets/fonts/FiraCode-VF.woff2") format("woff2-variations"); font-weight: 300 700; font-style: normal; font-display: swap; }',
        '@font-face { font-family: "Ubuntu Mono"; src: url("/assets/fonts/UbuntuMono-Regular.woff2") format("woff2"); font-weight: 400; font-style: normal; font-display: swap; }',
        '@font-face { font-family: "Ubuntu Mono"; src: url("/assets/fonts/UbuntuMono-Bold.woff2") format("woff2"); font-weight: 700; font-style: normal; font-display: swap; }',
        '@font-face { font-family: "Ubuntu Mono"; src: url("/assets/fonts/UbuntuMono-Italic.woff2") format("woff2"); font-weight: 400; font-style: italic; font-display: swap; }',
        '@font-face { font-family: "Ubuntu Mono"; src: url("/assets/fonts/UbuntuMono-BoldItalic.woff2") format("woff2"); font-weight: 700; font-style: italic; font-display: swap; }',
        '@font-face { font-family: "Victor Mono"; src: url("/assets/fonts/VictorMono-VF.woff2") format("woff2-variations"); font-weight: 100 700; font-style: normal; font-display: swap; }',
        '@font-face { font-family: "Victor Mono"; src: url("/assets/fonts/VictorMono-Italic-VF.woff2") format("woff2-variations"); font-weight: 100 700; font-style: italic; font-display: swap; }'
    ].join("\n");

    function getSelectedFont() {
        try {
            return localStorage.getItem("catscope-font") || "Fira Code";
        } catch (_) {
            return "Fira Code";
        }
    }

    function applyFont(fontName) {
        var family = FONT_FAMILIES[fontName] || '"Fira Code"';
        var value = family + ', "SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace';
        document.documentElement.style.setProperty("--catscope-mono-font", value);
        try { localStorage.setItem("catscope-font", fontName); } catch (_) {}

        // Re-inject font into all open windows' iframes
        for (var i = 0; i < WindowManager.windows.length; i++) {
            var win = WindowManager.windows[i];
            if (win.contentEl) {
                var iframe = win.contentEl.querySelector("iframe");
                if (iframe) {
                    injectFontIntoIframe(iframe);
                }
            }
        }
    }

    function injectFontIntoIframe(iframe) {
        try {
            var doc = iframe.contentDocument;
            if (!doc) return;
            var existing = doc.getElementById("catscope-font-style");
            var style = existing || doc.createElement("style");
            style.id = "catscope-font-style";
            var fontName = getSelectedFont();
            var family = FONT_FAMILIES[fontName] || '"Fira Code"';
            style.textContent = FONT_FACE_CSS + "\nbody, pre { font-family: " + family + ', "SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace; }';
            if (!existing) {
                doc.head.appendChild(style);
            }
        } catch (_) {}
    }

    // ---- Toast ----
    // All toasts, including upload progress toasts, share one container at
    // the bottom right so that they stack instead of overlapping.
    function getToastContainer() {
        var container = document.getElementById("toast-container");
        if (!container) {
            container = document.createElement("div");
            container.id = "toast-container";
            document.body.appendChild(container);
        }
        return container;
    }

    // showToast shows a message that disappears by itself. kind is
    // undefined (success), "info", "warning" or "error"; warnings and errors
    // stay longer.
    function showToast(message, kind) {
        var el = document.createElement("div");
        el.className = "toast" + (kind ? " toast-" + kind : "");
        el.textContent = message;
        getToastContainer().appendChild(el);
        var delay = kind === "warning" || kind === "error" ? 5000 : 2500;
        setTimeout(function () {
            el.classList.add("fade-out");
            setTimeout(function () { el.remove(); }, 500);
        }, delay);
    }

    // ---- WindowManager ----
    var WindowManager = {
        windows: [],
        nextOffset: 0,

        add: function (win) {
            this.windows.push(win);
            this.updateZIndices();
        },

        remove: function (win) {
            var idx = this.windows.indexOf(win);
            if (idx !== -1) this.windows.splice(idx, 1);
            this.updateZIndices();
        },

        create: function (path) {
            var win = new PreviewWindow(path);
            this.add(win);
            return win;
        },

        bringToFront: function (win) {
            var idx = this.windows.indexOf(win);
            if (idx !== -1) {
                this.windows.splice(idx, 1);
                this.windows.push(win);
                this.updateZIndices();
            }
        },

        updateZIndices: function () {
            for (var i = 0; i < this.windows.length; i++) {
                this.windows[i].el.style.zIndex = 100 + i;
            }
        },

        reloadByPath: function (path) {
            for (var i = 0; i < this.windows.length; i++) {
                if (this.windows[i].path === path) {
                    this.windows[i].reload();
                }
            }
        },

        showDeletedByPath: function (path) {
            for (var i = 0; i < this.windows.length; i++) {
                if (this.windows[i].path === path) {
                    this.windows[i].showDeleted();
                }
            }
        },

        getWatchedPaths: function () {
            var paths = [];
            for (var i = 0; i < this.windows.length; i++) {
                if (paths.indexOf(this.windows[i].path) === -1) {
                    paths.push(this.windows[i].path);
                }
            }
            return paths;
        },

        getCascadeOffset: function () {
            var offset = (this.nextOffset % 10) * 30;
            this.nextOffset++;
            return offset;
        },

        closeAll: function () {
            while (this.windows.length > 0) {
                this.windows[this.windows.length - 1].close();
            }
        },

        tileWindows: function () {
            var n = this.windows.length;
            if (n === 0) return;
            var main = document.getElementById("main");
            var W = main.offsetWidth;
            var H = main.offsetHeight;
            var rows = Math.ceil(Math.sqrt(n));
            var cols = Math.ceil(n / rows);
            var cellW = Math.floor(W / cols);
            var cellH = Math.floor(H / rows);
            for (var i = 0; i < n; i++) {
                var col = i % cols;
                var row = Math.floor(i / cols);
                var win = this.windows[i];
                win.el.style.left = (col * cellW) + "px";
                win.el.style.top = (row * cellH) + "px";
                win.el.style.width = cellW + "px";
                win.el.style.height = cellH + "px";
            }
        }
    };

    var RENDERABLE_EXTENSIONS = [
        ".md", ".json", ".yaml", ".yml",
        ".go", ".py", ".js", ".c", ".sql", ".css", ".html", ".xml",
        ".toml", ".log", ".txt", ".csv", ".tsv"
    ];

    function isRenderable(path) {
        return RENDERABLE_EXTENSIONS.indexOf(getExtension(path)) !== -1;
    }

    // ---- PreviewWindow ----
    function PreviewWindow(path) {
        this.path = path;
        this.textContent = null;
        this.isText = false;
        this.prettyMode = false;
        this.el = null;
        this.contentEl = null;
        this.copyBtnContainer = null;
        this.renderToggleBtn = null;
        this.init();
    }

    PreviewWindow.prototype.init = function () {
        var self = this;
        var main = document.getElementById("main");
        var offset = WindowManager.getCascadeOffset();

        this.el = document.createElement("div");
        this.el.className = "preview-window";
        this.el.style.left = (20 + offset) + "px";
        this.el.style.top = (20 + offset) + "px";

        // Title bar
        var titleBar = document.createElement("div");
        titleBar.className = "preview-titlebar";

        var title = document.createElement("span");
        title.className = "preview-title";
        title.textContent = this.path;
        titleBar.appendChild(title);

        // Placeholder for copy button (added dynamically based on Content-Type)
        this.copyBtnContainer = document.createElement("span");
        titleBar.appendChild(this.copyBtnContainer);
        this.detectTextAndEnableCopy();

        // Render toggle button (shown only for renderable file types)
        if (isRenderable(this.path)) {
            this.renderToggleBtn = document.createElement("button");
            this.renderToggleBtn.className = "btn render-toggle";
            this.renderToggleBtn.title = "Toggle pretty-print";
            this.renderToggleBtn.innerHTML = '<img src="/assets/icons/code.svg" alt="Toggle pretty-print">';
            this.renderToggleBtn.addEventListener("click", function (e) {
                e.stopPropagation();
                self.prettyMode = !self.prettyMode;
                self.renderToggleBtn.classList.toggle("active", self.prettyMode);
                self.loadContent();
            });
            titleBar.appendChild(this.renderToggleBtn);
        }

        // Close button
        var closeBtn = document.createElement("button");
        closeBtn.className = "btn";
        closeBtn.title = "Close";
        closeBtn.innerHTML = '<img src="/assets/icons/close.svg" alt="Close">';
        closeBtn.addEventListener("click", function (e) {
            e.stopPropagation();
            self.close();
        });
        titleBar.appendChild(closeBtn);

        this.el.appendChild(titleBar);

        // Content area
        this.contentEl = document.createElement("div");
        this.contentEl.className = "preview-content";
        this.el.appendChild(this.contentEl);

        // Resize handle
        var resizeHandle = document.createElement("div");
        resizeHandle.className = "preview-resize";
        this.el.appendChild(resizeHandle);

        // Load content
        this.loadContent();

        // Event: bring to front on click
        this.el.addEventListener("pointerdown", function () {
            WindowManager.bringToFront(self);
        });

        // Drag move
        this.setupDrag(titleBar);

        // Resize
        this.setupResize(resizeHandle);

        main.appendChild(this.el);

        // Send watch
        WS.send({ type: "watch", path: this.path });
    };

    PreviewWindow.prototype.loadContent = function () {
        var self = this;
        var ts = Date.now();
        this.contentEl.innerHTML = "";

        if (this.prettyMode && isRenderable(this.path)) {
            var iframe = document.createElement("iframe");
            // Defense in depth behind the server's Content-Security-Policy
            // (SPEC Section 4.6): no scripts run in the rendered page or in
            // a file that a relative link opens inside the iframe. Same
            // origin keeps the font and drop-guard injection working, and
            // the popup flags let links to other hosts open a normal tab.
            iframe.setAttribute("sandbox", "allow-same-origin allow-popups allow-popups-to-escape-sandbox");
            iframe.onload = function () {
                injectFontIntoIframe(iframe);
                attachIframeDropGuard(iframe);
            };
            iframe.src = "/render/" + this.path + "?t=" + ts;
            this.contentEl.appendChild(iframe);
            return;
        }

        if (isEPS(this.path)) {
            var img = document.createElement("img");
            img.src = "/preview/" + this.path + "?t=" + ts;
            img.onerror = function () {
                fetch("/preview/" + self.path)
                    .then(function (r) {
                        if (r.status === 501) {
                            self.contentEl.innerHTML =
                                '<div class="preview-error">' +
                                "Cannot preview because ImageMagick is not installed.<br>" +
                                '<a href="/save/' + self.path + '">Download file</a>' +
                                "</div>";
                        }
                    });
            };
            this.contentEl.appendChild(img);
        } else if (isImageFile(this.path)) {
            var img = document.createElement("img");
            img.src = "/preview/" + this.path + "?t=" + ts;
            this.contentEl.appendChild(img);
        } else if (isPDF(this.path)) {
            var iframe = document.createElement("iframe");
            iframe.src = "/preview/" + this.path + "?t=" + ts;
            this.contentEl.appendChild(iframe);
        } else if (isCSV(this.path)) {
            this.loadCSVContent();
        } else {
            var iframe = document.createElement("iframe");
            // Defense in depth behind the server's Content-Security-Policy
            // (SPEC Section 4.6): no scripts run in the previewed file. Same
            // origin keeps the font and drop-guard injection working. The
            // PDF iframe above has no sandbox: Chrome's viewer needs none.
            iframe.setAttribute("sandbox", "allow-same-origin");
            iframe.onload = function () {
                injectFontIntoIframe(iframe);
                attachIframeDropGuard(iframe);
            };
            iframe.src = "/preview/" + this.path + "?t=" + ts;
            this.contentEl.appendChild(iframe);
        }
    };

    PreviewWindow.prototype.loadCSVContent = function () {
        var self = this;
        var delimiter = getExtension(this.path) === ".tsv" ? "\t" : ",";

        fetch("/file/" + this.path)
            .then(function (r) { return r.text(); })
            .then(function (text) {
                self.contentEl.innerHTML = "";
                var lines = text.replace(/\r\n/g, "\n").replace(/\r/g, "\n").split("\n");
                // Remove trailing empty line
                while (lines.length > 0 && lines[lines.length - 1] === "") {
                    lines.pop();
                }
                if (lines.length === 0) return;

                var rows = [];
                for (var i = 0; i < lines.length; i++) {
                    rows.push(lines[i].split(delimiter));
                }

                var wrapper = document.createElement("div");
                wrapper.className = "csv-table-wrapper";

                var table = document.createElement("table");
                table.className = "csv-table";

                // Header
                var thead = document.createElement("thead");
                var headerRow = document.createElement("tr");
                for (var c = 0; c < rows[0].length; c++) {
                    var th = document.createElement("th");
                    th.textContent = rows[0][c];
                    var arrow = document.createElement("span");
                    arrow.className = "sort-arrow";
                    th.appendChild(arrow);
                    th.addEventListener("click", (function (colIdx) {
                        return function () { sortCSVTable(table, colIdx); };
                    })(c));
                    headerRow.appendChild(th);
                }
                thead.appendChild(headerRow);
                table.appendChild(thead);

                // Body
                var tbody = document.createElement("tbody");
                for (var r = 1; r < rows.length; r++) {
                    var tr = document.createElement("tr");
                    for (var c = 0; c < rows[r].length; c++) {
                        var td = document.createElement("td");
                        td.textContent = rows[r][c];
                        tr.appendChild(td);
                    }
                    tbody.appendChild(tr);
                }
                table.appendChild(tbody);

                wrapper.appendChild(table);
                self.contentEl.appendChild(wrapper);
            });
    };

    function sortCSVTable(table, colIndex) {
        var thead = table.querySelector("thead");
        var tbody = table.querySelector("tbody");
        var ths = thead.querySelectorAll("th");
        var currentTh = ths[colIndex];

        // Determine sort direction
        var ascending = currentTh.getAttribute("data-sort") !== "asc";

        // Clear all sort indicators
        for (var i = 0; i < ths.length; i++) {
            ths[i].removeAttribute("data-sort");
            ths[i].querySelector(".sort-arrow").textContent = "";
        }

        currentTh.setAttribute("data-sort", ascending ? "asc" : "desc");
        currentTh.querySelector(".sort-arrow").textContent = ascending ? " \u25B2" : " \u25BC";

        var rows = Array.prototype.slice.call(tbody.querySelectorAll("tr"));
        rows.sort(function (a, b) {
            var aText = (a.cells[colIndex] || {}).textContent || "";
            var bText = (b.cells[colIndex] || {}).textContent || "";
            var aNum = parseFloat(aText);
            var bNum = parseFloat(bText);
            var result;
            if (!isNaN(aNum) && !isNaN(bNum)) {
                result = aNum - bNum;
            } else {
                result = aText.localeCompare(bText);
            }
            return ascending ? result : -result;
        });

        for (var i = 0; i < rows.length; i++) {
            tbody.appendChild(rows[i]);
        }
    }

    PreviewWindow.prototype.detectTextAndEnableCopy = function () {
        var self = this;
        fetch("/file/" + this.path, { method: "HEAD" })
            .then(function (r) {
                var ct = (r.headers.get("Content-Type") || "").split(";")[0].trim();
                if (ct.indexOf("text/") === 0 || ct === "application/json" ||
                    ct === "application/xml" || ct === "application/javascript") {
                    self.isText = true;
                    if (!self.copyBtnContainer.hasChildNodes()) {
                        var copyBtn = document.createElement("button");
                        copyBtn.className = "btn";
                        copyBtn.title = "Copy to clipboard";
                        copyBtn.innerHTML = '<img src="/assets/icons/clipboard.svg" alt="Copy">';
                        copyBtn.addEventListener("click", function (e) {
                            e.stopPropagation();
                            self.copyToClipboard();
                        });
                        self.copyBtnContainer.appendChild(copyBtn);
                    }
                    return fetch("/file/" + self.path)
                        .then(function (r2) { return r2.text(); })
                        .then(function (text) { self.textContent = text; });
                }
            });
    };

    PreviewWindow.prototype.reload = function () {
        this.loadContent();
        if (this.isText) {
            var self = this;
            fetch("/file/" + this.path)
                .then(function (r) { return r.text(); })
                .then(function (text) { self.textContent = text; });
        }
    };

    PreviewWindow.prototype.showDeleted = function () {
        this.contentEl.innerHTML =
            '<div class="preview-error">File has been deleted.</div>';
    };

    PreviewWindow.prototype.copyToClipboard = function () {
        if (this.textContent !== null) {
            navigator.clipboard.writeText(this.textContent).then(function () {
                showToast("Copied to clipboard");
            });
        }
    };

    PreviewWindow.prototype.close = function () {
        WS.send({ type: "unwatch", path: this.path });
        this.el.remove();
        WindowManager.remove(this);
    };

    PreviewWindow.prototype.setupDrag = function (handle) {
        var self = this;
        var startX, startY, origLeft, origTop;

        handle.addEventListener("pointerdown", function (e) {
            if (e.target.closest(".btn")) return;
            e.preventDefault();
            startX = e.clientX;
            startY = e.clientY;
            origLeft = self.el.offsetLeft;
            origTop = self.el.offsetTop;
            handle.setPointerCapture(e.pointerId);

            function onMove(e) {
                self.el.style.left = snap(origLeft + e.clientX - startX) + "px";
                self.el.style.top = snap(origTop + e.clientY - startY) + "px";
            }
            function onUp(e) {
                handle.releasePointerCapture(e.pointerId);
                handle.removeEventListener("pointermove", onMove);
                handle.removeEventListener("pointerup", onUp);
            }
            handle.addEventListener("pointermove", onMove);
            handle.addEventListener("pointerup", onUp);
        });
    };

    PreviewWindow.prototype.setupResize = function (handle) {
        var self = this;

        handle.addEventListener("pointerdown", function (e) {
            e.preventDefault();
            e.stopPropagation();
            var startX = e.clientX;
            var startY = e.clientY;
            var origW = self.el.offsetWidth;
            var origH = self.el.offsetHeight;
            handle.setPointerCapture(e.pointerId);

            function onMove(e) {
                var w = Math.max(200, snap(origW + e.clientX - startX));
                var h = Math.max(100, snap(origH + e.clientY - startY));
                self.el.style.width = w + "px";
                self.el.style.height = h + "px";
            }
            function onUp(e) {
                handle.releasePointerCapture(e.pointerId);
                handle.removeEventListener("pointermove", onMove);
                handle.removeEventListener("pointerup", onUp);
            }
            handle.addEventListener("pointermove", onMove);
            handle.addEventListener("pointerup", onUp);
        });
    };

    // ---- Directory Watcher ----
    var DirWatcher = {
        dirs: {}, // path -> { ul: element, level: number }

        add: function (path, ul, level) {
            this.dirs[path] = { ul: ul, level: level };
        },

        remove: function (path) {
            delete this.dirs[path];
        },

        refresh: function (path) {
            var entry = this.dirs[path];
            if (entry) {
                // Collect expanded descendant paths before refresh
                var expandedChildren = [];
                var prefix = path === "" ? "" : path + "/";
                var allPaths = Object.keys(this.dirs);
                for (var i = 0; i < allPaths.length; i++) {
                    if (allPaths[i] !== path && allPaths[i].indexOf(prefix) === 0) {
                        expandedChildren.push(allPaths[i]);
                    }
                }
                return loadDirectory(path, entry.ul, entry.level, expandedChildren);
            }
            return Promise.resolve();
        },

        getWatchedPaths: function () {
            return Object.keys(this.dirs);
        }
    };

    // ---- WebSocket ----
    var WS = {
        ws: null,
        reconnectDelay: 1000,
        maxDelay: 30000,

        connect: function () {
            var self = this;
            var status = document.getElementById("connection-status");
            var proto = location.protocol === "https:" ? "wss:" : "ws:";
            this.ws = new WebSocket(proto + "//" + location.host + "/ws");

            this.ws.onopen = function () {
                status.textContent = "";
                self.reconnectDelay = 1000;
                // Re-send watch messages for preview windows
                var paths = WindowManager.getWatchedPaths();
                for (var i = 0; i < paths.length; i++) {
                    self.send({ type: "watch", path: paths[i] });
                }
                // Re-send watch_dir messages for expanded directories
                var dirPaths = DirWatcher.getWatchedPaths();
                for (var i = 0; i < dirPaths.length; i++) {
                    self.send({ type: "watch_dir", path: dirPaths[i] });
                }
            };

            this.ws.onmessage = function (e) {
                var msg;
                try { msg = JSON.parse(e.data); } catch (_) { return; }
                switch (msg.type) {
                    case "file_modified":
                    case "file_renamed":
                        WindowManager.reloadByPath(msg.path);
                        break;
                    case "file_deleted":
                        WindowManager.showDeletedByPath(msg.path);
                        break;
                    case "dir_changed":
                        DirWatcher.refresh(msg.path);
                        break;
                }
            };

            this.ws.onclose = function () {
                // Keep one announcement across failed retries.
                if (!status.textContent) {
                    status.textContent = "Live updates disconnected. Reconnecting…";
                }
                setTimeout(function () { self.reconnect(); }, self.reconnectDelay);
            };

            this.ws.onerror = function () {
                // onclose will fire after onerror
            };
        },

        reconnect: function () {
            this.reconnectDelay = Math.min(this.reconnectDelay * 2, this.maxDelay);
            this.connect();
        },

        send: function (msg) {
            if (this.ws && this.ws.readyState === WebSocket.OPEN) {
                this.ws.send(JSON.stringify(msg));
            }
        }
    };

    // ---- File Tree ----
    // TreeLoads maps a directory path ("" for the root) to the promise of
    // its latest listing load.
    var TreeLoads = {};

    function encodePath(path) {
        if (path === "") return "";
        return path.split("/").map(encodeURIComponent).join("/");
    }

    function findTreeLi(path) {
        return document.querySelector('#file-tree li[data-path="' + CSS.escape(path) + '"]');
    }

    // expandDir expands the directory row li (at the given tree level) as a
    // click does: it loads the listing and starts watching the directory.
    // It returns a promise that settles when the listing is shown.
    function expandDir(li, entryPath, level) {
        if (li.getAttribute("data-opened") === "true") {
            return TreeLoads[entryPath] || Promise.resolve();
        }
        li.setAttribute("data-opened", "true");
        var childUl = document.createElement("ul");
        childUl.className = "dir-children";
        li.appendChild(childUl);
        var loaded = loadDirectory(entryPath, childUl, level + 1);
        WS.send({ type: "watch_dir", path: entryPath });
        DirWatcher.add(entryPath, childUl, level + 1);
        return loaded;
    }

    function collapseDir(li, entryPath) {
        li.setAttribute("data-opened", "false");
        var childUl = li.querySelector(".dir-children");
        if (childUl) childUl.remove();
        WS.send({ type: "unwatch_dir", path: entryPath });
        DirWatcher.remove(entryPath);
    }

    // expandTreePath expands every directory from the root down to path.
    // It returns a promise that settles when the deepest listing is shown.
    function expandTreePath(path) {
        var chain = TreeLoads[""] || Promise.resolve();
        if (path === "") return chain;
        var parts = path.split("/");
        parts.forEach(function (_, i) {
            var p = parts.slice(0, i + 1).join("/");
            chain = chain.then(function () {
                var li = findTreeLi(p);
                if (!li) return undefined;
                var level = parseInt(li.getAttribute("data-level"), 10) || 0;
                return expandDir(li, p, level);
            });
        });
        return chain;
    }

    function loadDirectory(path, parentUl, level, expandedChildren) {
        // Ignore a response that arrives after a newer load of the same list.
        var seq = (parseInt(parentUl.getAttribute("data-load-seq"), 10) || 0) + 1;
        parentUl.setAttribute("data-load-seq", String(seq));
        var promise = fetch("/api/lsdir/" + encodePath(path))
            .then(function (r) {
                if (!r.ok) return [];
                return r.json();
            })
            .then(function (entries) {
                if (parentUl.getAttribute("data-load-seq") !== String(seq)) return undefined;
                var childLoads = [];
                parentUl.innerHTML = "";
                for (var i = 0; i < entries.length; i++) {
                    var entry = entries[i];
                    var li = document.createElement("li");
                    li.setAttribute("data-path", entry.path);
                    li.setAttribute("data-type", entry.type);
                    li.setAttribute("data-level", String(level));
                    var div = document.createElement("div");
                    div.className = "dir-entry";
                    div.setAttribute("data-path", entry.path);
                    div.setAttribute("data-type", entry.type);
                    div.style.paddingLeft = (8 + level * 20) + "px";

                    var icon = document.createElement("img");
                    icon.className = "icon";

                    if (entry.type === "dir") {
                        icon.src = "/assets/icons/folder.svg";
                        var nameSpan = document.createElement("span");
                        nameSpan.className = "name";
                        nameSpan.textContent = entry.name;

                        div.appendChild(icon);
                        div.appendChild(nameSpan);

                        // Toggle expand/collapse
                        (function (entryPath, li, lv) {
                            div.addEventListener("click", function () {
                                if (li.getAttribute("data-opened") === "true") {
                                    collapseDir(li, entryPath);
                                } else {
                                    expandDir(li, entryPath, lv);
                                }
                            });
                        })(entry.path, li, level);
                    } else {
                        icon.src = "/assets/icons/file.svg";
                        var nameSpan = document.createElement("span");
                        nameSpan.className = "name";
                        nameSpan.textContent = entry.name;

                        div.appendChild(icon);
                        div.appendChild(nameSpan);

                        // Download button
                        var dlBtn = document.createElement("button");
                        dlBtn.className = "action-btn";
                        dlBtn.title = "Download";
                        dlBtn.innerHTML = '<img src="/assets/icons/download.svg" alt="Download">';
                        (function (entryPath) {
                            dlBtn.addEventListener("click", function (e) {
                                e.stopPropagation();
                                var a = document.createElement("a");
                                a.href = "/save/" + entryPath;
                                a.download = "";
                                a.click();
                            });
                        })(entry.path);
                        div.appendChild(dlBtn);

                        // Click to preview
                        (function (entryPath) {
                            nameSpan.addEventListener("click", function (e) {
                                e.stopPropagation();
                                WindowManager.create(entryPath);
                            });
                        })(entry.path);
                    }

                    li.appendChild(div);
                    parentUl.appendChild(li);
                }

                // Re-expand previously expanded subdirectories
                if (expandedChildren && expandedChildren.length > 0) {
                    var expandedSet = {};
                    for (var i = 0; i < expandedChildren.length; i++) {
                        expandedSet[expandedChildren[i]] = true;
                    }

                    // Build a map of entry path -> index for directories in this response
                    var dirEntryIndices = {};
                    for (var i = 0; i < entries.length; i++) {
                        if (entries[i].type === "dir") {
                            dirEntryIndices[entries[i].path] = i;
                        }
                    }

                    var lis = parentUl.querySelectorAll(":scope > li");

                    for (var i = 0; i < entries.length; i++) {
                        if (entries[i].type !== "dir") continue;
                        var entryPath = entries[i].path;
                        if (!expandedSet[entryPath]) continue;

                        // This directory was previously expanded and still exists
                        var li = lis[i];
                        li.setAttribute("data-opened", "true");
                        var childUl = document.createElement("ul");
                        childUl.className = "dir-children";
                        li.appendChild(childUl);

                        // Collect descendant expanded paths for recursive re-expansion
                        var subPrefix = entryPath + "/";
                        var subExpanded = [];
                        for (var j = 0; j < expandedChildren.length; j++) {
                            if (expandedChildren[j] !== entryPath && expandedChildren[j].indexOf(subPrefix) === 0) {
                                subExpanded.push(expandedChildren[j]);
                            }
                        }

                        childLoads.push(loadDirectory(entryPath, childUl, level + 1, subExpanded.length > 0 ? subExpanded : undefined));
                        DirWatcher.add(entryPath, childUl, level + 1);
                    }

                    // Clean up expanded paths whose directories no longer exist
                    var prefix = path === "" ? "" : path + "/";
                    for (var i = 0; i < expandedChildren.length; i++) {
                        var childPath = expandedChildren[i];
                        // Find the immediate child directory name
                        var rest = childPath.substring(prefix.length);
                        var slashIdx = rest.indexOf("/");
                        var immediatePath = slashIdx === -1 ? childPath : prefix + rest.substring(0, slashIdx);
                        if (dirEntryIndices[immediatePath] === undefined) {
                            DirWatcher.remove(childPath);
                            WS.send({ type: "unwatch_dir", path: childPath });
                        }
                    }
                }

                // Re-rendering drops the classes of drop targets and of
                // uploaded rows, so apply them again.
                refreshTreeMarks();
                return Promise.all(childLoads);
            })
            .catch(function (err) {
                console.error("failed to load directory", path, err);
            });
        TreeLoads[path] = promise;
        return promise;
    }

    // ---- Upload ----
    // Settings passed by the server in data- attributes of <body>.
    var UPLOAD_ENABLED = document.body.getAttribute("data-upload-enabled") === "true";
    var MAX_UPLOAD_SIZE = parseInt(document.body.getAttribute("data-max-upload-size"), 10) || 0;
    var LAST_DEST_KEY = "catscope-upload-dest";
    var SPRING_LOAD_DELAY = 800;
    var SAVED_HIGHLIGHT_MS = 4000;

    function joinPath(dir, name) {
        return dir === "" ? name : dir + "/" + name;
    }

    function parentPath(path) {
        var i = path.lastIndexOf("/");
        return i === -1 ? "" : path.substring(0, i);
    }

    function destLabel(path) {
        return path === "" ? "/ (top)" : "/" + path + "/";
    }

    function formatSize(n) {
        var units = [["GB", 1073741824], ["MB", 1048576], ["KB", 1024]];
        for (var i = 0; i < units.length; i++) {
            if (n >= units[i][1]) {
                var v = n / units[i][1];
                return (v % 1 === 0 ? String(v) : v.toFixed(1)) + " " + units[i][0];
            }
        }
        return n + " B";
    }

    function getLastDest() {
        try {
            var v = localStorage.getItem(LAST_DEST_KEY);
            return v === null ? "" : v;
        } catch (_) {
            return "";
        }
    }

    function setLastDest(path) {
        try { localStorage.setItem(LAST_DEST_KEY, path); } catch (_) {}
    }

    function clearLastDest() {
        try { localStorage.removeItem(LAST_DEST_KEY); } catch (_) {}
    }

    // fetchDirEntries resolves to a map of entry name -> "file" | "dir" for
    // the directory path, or to null when it cannot be listed.
    function fetchDirEntries(path) {
        return fetch("/api/lsdir/" + encodePath(path), { cache: "no-store" })
            .then(function (r) { return r.ok ? r.json() : null; })
            .then(function (list) {
                if (!list) return null;
                var map = {};
                for (var i = 0; i < list.length; i++) map[list[i].name] = list[i].type;
                return map;
            })
            .catch(function () { return null; });
    }

    // resolveDefaultDest resolves to the last destination of a successful
    // upload when it still exists, and to the top otherwise.
    function resolveDefaultDest() {
        var last = getLastDest();
        if (last === "") return Promise.resolve("");
        return fetchDirEntries(last).then(function (entries) {
            if (entries === null) {
                clearLastDest();
                return "";
            }
            return last;
        });
    }

    // ---- Upload items ----
    // An item is one file to upload. status is one of: ready, queued,
    // sending, done, failed, conflict (409 from the server), aborted,
    // unknown (aborted after the body was sent) and skipped. action is
    // upload (no existing file), rename, overwrite or skip.
    function makeItem(file) {
        var item = {
            file: file,
            name: (file.name || "").normalize("NFC"),
            size: file.size,
            conflict: null,
            action: "upload",
            status: "ready",
            progress: 0,
            savedName: "",
            error: "",
            dest: "",
            xhr: null,
            bodySent: false,
            batch: null
        };
        if (MAX_UPLOAD_SIZE > 0 && file.size > MAX_UPLOAD_SIZE) {
            item.status = "failed";
            item.tooLarge = true;
            item.error = "Exceeds the upload size limit (" + formatSize(MAX_UPLOAD_SIZE) + ")";
        }
        return item;
    }

    // makeItems turns files into items. Of several files with the same name
    // the last one wins, so one upload never sends a name twice.
    function makeItems(files) {
        var items = [];
        for (var i = 0; i < files.length; i++) {
            var item = makeItem(files[i]);
            for (var j = 0; j < items.length; j++) {
                if (items[j].name === item.name) {
                    items.splice(j, 1);
                    break;
                }
            }
            items.push(item);
        }
        return items;
    }

    // markConflicts records, for each item, whether entries (from
    // fetchDirEntries) has the same name, and picks the default action. It
    // returns the number of items that did not have a conflict before.
    function markConflicts(items, entries) {
        var added = 0;
        for (var i = 0; i < items.length; i++) {
            var item = items[i];
            var type = entries[item.name];
            var conflict = type ? (type === "dir" ? "dir" : "file") : null;
            if (conflict && !item.conflict) added++;
            item.conflict = conflict;
            if (!conflict) {
                // Rename, overwrite and skip only apply to a conflict.
                item.action = "upload";
            } else if (item.action === "upload" || (conflict === "dir" && item.action === "overwrite")) {
                item.action = "rename";
            }
        }
        return added;
    }

    function isFinal(item) {
        return item.status !== "ready" && item.status !== "queued" && item.status !== "sending";
    }

    function isFailure(item) {
        return item.status === "failed" || item.status === "conflict" ||
            item.status === "aborted" || item.status === "unknown";
    }

    // itemStatusText describes the state of an item for the dialog and the
    // progress toast. conflictIsFailure is set for tree drops, where a 409
    // is reported as a failure instead of being offered for a new choice.
    function itemStatusText(item, conflictIsFailure) {
        switch (item.status) {
            case "queued": return "Waiting";
            case "sending": return item.bodySent ? "Saving\u2026" : Math.round(item.progress * 100) + "%";
            case "done":
                if (item.savedName && item.savedName !== item.name) return "Uploaded as " + item.savedName;
                return item.action === "overwrite" ? "Uploaded (overwritten)" : "Uploaded";
            case "failed": return item.error;
            case "conflict":
                return conflictIsFailure ? item.error : item.error + "; choose again to upload it";
            case "aborted": return "Aborted";
            case "unknown": return "Result unknown (check the destination folder)";
            case "skipped": return "Skipped";
        }
        return "";
    }

    // ---- Upload queue ----
    // One queue for the whole page sends files one at a time, in the order
    // in which they were added, whether they come from the dialog or from a
    // drop on the tree.
    function UploadBatch(dest, items, hooks) {
        this.dest = dest;
        this.items = items;
        this.hooks = hooks;
        this.remaining = items.length;
        for (var i = 0; i < items.length; i++) {
            items[i].batch = this;
            items[i].dest = dest;
            items[i].status = "queued";
            items[i].progress = 0;
            items[i].bodySent = false;
        }
    }

    UploadBatch.prototype.itemFinished = function () {
        this.remaining--;
        this.hooks.onUpdate();
        if (this.remaining === 0) this.finish();
    };

    UploadBatch.prototype.finish = function () {
        var saved = [];
        for (var i = 0; i < this.items.length; i++) {
            if (this.items[i].status === "done") saved.push(this.items[i].savedName);
        }
        if (saved.length > 0) {
            setLastDest(this.dest);
            revealUploaded(this.dest, saved);
        }
        this.hooks.onDone(this);
    };

    var UploadQueue = {
        pending: [],
        current: null,

        enqueue: function (batch) {
            if (batch.items.length === 0) {
                setTimeout(function () { batch.finish(); }, 0);
                return;
            }
            for (var i = 0; i < batch.items.length; i++) this.pending.push(batch.items[i]);
            this.pump();
        },

        pump: function () {
            var self = this;
            if (this.current) return;
            var item = this.pending.shift();
            if (!item) return;
            this.current = item;
            sendItem(item, function () {
                self.current = null;
                item.batch.itemFinished(item);
                self.pump();
            });
        },

        // abort stops the items for which match returns true: waiting items
        // are dropped and the transfer in progress is aborted.
        abort: function (match) {
            var dropped = [];
            this.pending = this.pending.filter(function (item) {
                if (!match(item)) return true;
                item.status = "aborted";
                dropped.push(item);
                return false;
            });
            if (this.current && match(this.current) && this.current.xhr) {
                this.current.xhr.abort();
            }
            for (var i = 0; i < dropped.length; i++) dropped[i].batch.itemFinished(dropped[i]);
        }
    };

    function conflictParam(item) {
        if (item.action === "rename" || item.action === "overwrite") return item.action;
        return "fail";
    }

    function sendItem(item, done) {
        var url = "/api/upload/" + encodePath(item.batch.dest) +
            "?name=" + encodeURIComponent(item.name) +
            "&conflict=" + conflictParam(item);
        var xhr = new XMLHttpRequest();
        var finished = false;
        function finish() {
            if (finished) return;
            finished = true;
            item.xhr = null;
            done();
        }
        item.xhr = xhr;
        item.status = "sending";
        item.progress = 0;
        item.bodySent = item.size === 0;
        xhr.open("POST", url);
        xhr.setRequestHeader("Content-Type", "application/octet-stream");
        xhr.upload.onprogress = function (e) {
            if (e.lengthComputable && e.total > 0) item.progress = e.loaded / e.total;
            item.batch.hooks.onUpdate();
        };
        xhr.upload.onload = function () {
            item.bodySent = true;
            item.progress = 1;
            item.batch.hooks.onUpdate();
        };
        xhr.onload = function () {
            var body = null;
            try { body = JSON.parse(xhr.responseText); } catch (_) {}
            if (xhr.status >= 200 && xhr.status < 300) {
                item.status = "done";
                item.savedName = (body && body.name) || item.name;
            } else if (xhr.status === 409) {
                item.status = "conflict";
                item.error = (body && body.error === "is_directory" ?
                    "A folder with the same name exists" :
                    "A file with the same name already exists") + " (409)";
            } else if (xhr.status === 401) {
                item.status = "failed";
                item.error = "Not logged in; reload the page (401)";
            } else {
                item.status = "failed";
                item.error = ((body && body.message) || xhr.statusText || "Upload failed") + " (" + xhr.status + ")";
            }
            finish();
        };
        xhr.onerror = function () {
            item.status = "failed";
            item.error = "Network error";
            finish();
        };
        xhr.onabort = function () {
            // Once the whole body has been sent the server may already have
            // saved the file; a new listing cannot tell a rename or an
            // overwrite apart, so the result is reported as unknown.
            item.status = item.bodySent ? "unknown" : "aborted";
            finish();
        };
        xhr.send(item.file);
    }

    // ---- Tree marks ----
    // Highlights in the tree are kept outside the DOM because a dir_changed
    // notification re-renders the rows; refreshTreeMarks applies them again.
    var TreeMarks = {
        dropDest: null,   // destination directory of the drag ("" = top), or null
        dropSource: null, // file row under the pointer, or null
        saved: {},        // path -> true for rows highlighted after an upload
        scrollTo: null    // saved row to scroll into view once it is shown
    };

    function refreshTreeMarks() {
        var tree = document.getElementById("file-tree");
        var sidebar = document.getElementById("sidebar");
        if (!tree || !sidebar) return;
        var marked = tree.querySelectorAll(".upload-drop-target, .upload-drop-source, .upload-saved");
        for (var i = 0; i < marked.length; i++) {
            marked[i].classList.remove("upload-drop-target", "upload-drop-source", "upload-saved");
        }
        sidebar.classList.toggle("upload-drop-top", TreeMarks.dropDest === "");
        if (TreeMarks.dropDest) {
            var destLi = findTreeLi(TreeMarks.dropDest);
            if (destLi) destLi.classList.add("upload-drop-target");
        }
        if (TreeMarks.dropSource) {
            var srcLi = findTreeLi(TreeMarks.dropSource);
            if (srcLi) srcLi.firstElementChild.classList.add("upload-drop-source");
        }
        var paths = Object.keys(TreeMarks.saved);
        for (var j = 0; j < paths.length; j++) {
            var li = findTreeLi(paths[j]);
            if (!li) continue;
            li.firstElementChild.classList.add("upload-saved");
            if (TreeMarks.scrollTo === paths[j]) {
                TreeMarks.scrollTo = null;
                li.firstElementChild.scrollIntoView({ block: "nearest" });
            }
        }
    }

    // revealUploaded expands the tree down to dest and highlights the saved
    // files for a few seconds. No window is opened.
    function revealUploaded(dest, names) {
        var paths = names.map(function (n) { return joinPath(dest, n); });
        for (var i = 0; i < paths.length; i++) TreeMarks.saved[paths[i]] = true;
        TreeMarks.scrollTo = paths[0];
        var wasOpen = dest === "" || !!DirWatcher.dirs[dest];
        expandTreePath(dest).then(function () {
            // An open directory may still show the listing from before the
            // upload; its dir_changed notification can arrive later.
            if (wasOpen) return DirWatcher.refresh(dest);
            return undefined;
        }).then(refreshTreeMarks);
        setTimeout(function () {
            for (var i = 0; i < paths.length; i++) delete TreeMarks.saved[paths[i]];
            refreshTreeMarks();
        }, SAVED_HIGHLIGHT_MS);
    }

    // ---- Progress toast ----
    // Uploads started by a drop on the tree report in a toast. Drops made
    // while it is still running are added to the same toast.
    var UploadToast = {
        el: null,        // the toast that new tree drops are added to
        items: [],       // items of that toast
        finished: true,

        add: function (dest, items) {
            var self = this;
            if (!this.el || this.finished) this.create();
            for (var i = 0; i < items.length; i++) {
                items[i].dest = dest;
                this.items.push(items[i]);
            }
            var sendable = items.filter(function (item) { return item.status === "ready"; });
            var toast = this.el;
            var batch = new UploadBatch(dest, sendable, {
                onUpdate: function () { if (self.el === toast) self.render(); },
                onDone: function () { if (self.el === toast) self.checkDone(); }
            });
            this.render();
            UploadQueue.enqueue(batch);
            this.checkDone();
        },

        create: function () {
            var self = this;
            // An earlier toast stays until it fades or is closed.
            var items = [];
            this.items = items;
            this.finished = false;
            var el = document.createElement("div");
            el.className = "upload-toast";
            el.setAttribute("role", "status");
            var head = document.createElement("div");
            head.className = "upload-toast-head";
            var title = document.createElement("span");
            title.className = "upload-toast-title";
            head.appendChild(title);
            var abortBtn = document.createElement("button");
            abortBtn.className = "upload-toast-abort";
            abortBtn.textContent = "Abort";
            abortBtn.addEventListener("click", function () {
                // Only the files of this toast are aborted.
                UploadQueue.abort(function (item) { return items.indexOf(item) !== -1; });
            });
            head.appendChild(abortBtn);
            var closeBtn = document.createElement("button");
            closeBtn.className = "upload-toast-close";
            closeBtn.title = "Close";
            closeBtn.setAttribute("aria-label", "Close");
            closeBtn.textContent = "\u2715";
            closeBtn.addEventListener("click", function () {
                el.remove();
                if (self.el === el) {
                    self.el = null;
                    self.items = [];
                    self.finished = true;
                }
            });
            head.appendChild(closeBtn);
            el.appendChild(head);
            var list = document.createElement("ul");
            list.className = "upload-toast-list";
            el.appendChild(list);
            getToastContainer().appendChild(el);
            this.el = el;
        },

        render: function () {
            if (!this.el) return;
            var total = this.items.length;
            var finals = 0, failures = 0;
            for (var i = 0; i < total; i++) {
                if (isFinal(this.items[i])) finals++;
                if (isFailure(this.items[i])) failures++;
            }
            var title = this.el.querySelector(".upload-toast-title");
            if (!this.finished) {
                title.textContent = "Uploading " + Math.min(finals + 1, total) + " of " + total + "\u2026";
            } else if (failures === 0) {
                title.textContent = "Uploaded " + total + (total === 1 ? " file" : " files");
            } else {
                title.textContent = "Upload finished: " + failures + " of " + total + " failed";
            }
            this.el.classList.toggle("error", this.finished && failures > 0);
            this.el.querySelector(".upload-toast-abort").hidden = this.finished;
            this.el.querySelector(".upload-toast-close").hidden = !this.finished;

            var list = this.el.querySelector(".upload-toast-list");
            list.textContent = "";
            for (var j = 0; j < total; j++) {
                var item = this.items[j];
                var li = document.createElement("li");
                li.className = "upload-toast-item status-" + item.status;
                var name = document.createElement("span");
                name.className = "upload-toast-name";
                name.textContent = item.name;
                name.title = destLabel(item.dest) + item.name;
                li.appendChild(name);
                var state = document.createElement("span");
                state.className = "upload-toast-state";
                state.textContent = itemStatusText(item, true);
                li.appendChild(state);
                if (item.status === "sending") {
                    var bar = document.createElement("div");
                    bar.className = "upload-progress";
                    var fill = document.createElement("i");
                    fill.style.width = Math.round(item.progress * 100) + "%";
                    bar.appendChild(fill);
                    li.appendChild(bar);
                }
                list.appendChild(li);
            }
        },

        // checkDone marks the toast finished once all its files are. A toast
        // without failures fades after a few seconds; one with failures
        // stays until it is closed.
        checkDone: function () {
            var self = this;
            if (this.finished) return;
            for (var i = 0; i < this.items.length; i++) {
                if (!isFinal(this.items[i])) {
                    this.render();
                    return;
                }
            }
            this.finished = true;
            this.render();
            if (!this.items.some(isFailure)) {
                var el = this.el;
                setTimeout(function () {
                    el.classList.add("fade-out");
                    setTimeout(function () {
                        el.remove();
                        if (self.el === el) self.el = null;
                    }, 500);
                }, 3000);
            }
        }
    };

    // uploadToTree uploads files dropped on the tree into dest right away.
    // When a file with the same name exists there, the dialog opens with
    // dest chosen instead, holding all files of the drop.
    function uploadToTree(files, dest) {
        var items = makeItems(files);
        fetchDirEntries(dest).then(function (entries) {
            if (entries === null) {
                showToast("The destination folder no longer exists: " + destLabel(dest), "error");
                return;
            }
            markConflicts(items, entries);
            var conflicts = items.filter(function (item) { return item.conflict; });
            if (UploadDialog.isOpen()) {
                UploadDialog.addItems(items);
                return;
            }
            if (conflicts.length > 0) {
                UploadDialog.open(items, dest,
                    (conflicts.length === 1 ? "A file with the same name exists" : "Files with the same names exist") +
                    " in " + destLabel(dest) + ".");
                return;
            }
            UploadToast.add(dest, items);
        });
    }

    // ---- Upload dialog ----
    var UploadDialog = {
        state: null,    // null (closed), "edit", "busy" or "done"
        items: [],
        dest: null,     // chosen destination, null while it is being resolved
        entries: null,  // listing of dest for the conflict check, null while loading
        entriesSeq: 0,
        checking: false,
        reason: "",
        notice: "",
        batch: null,
        closeTimer: null,

        isOpen: function () {
            return this.state !== null;
        },

        el: function (selector) {
            return document.querySelector("#upload-modal " + selector);
        },

        // open shows the dialog with items (or an empty list). dest is the
        // destination to choose, or null for the default (the last
        // destination of a successful upload, else the top).
        open: function (items, dest, reason) {
            var self = this;
            if (!UPLOAD_ENABLED) return;
            if (this.isOpen()) {
                this.addItems(items || []);
                return;
            }
            clearTimeout(this.closeTimer);
            this.state = "edit";
            this.items = [];
            this.dest = null;
            this.entries = null;
            this.batch = null;
            this.checking = false;
            this.reason = reason || "";
            this.notice = "";
            this.addItems(items || [], true);
            document.getElementById("upload-modal").hidden = false;
            this.render();
            var destPromise = dest === null || dest === undefined ? resolveDefaultDest() : Promise.resolve(dest);
            destPromise.then(function (d) {
                if (self.state !== "edit") return;
                self.initDestTree(d);
                self.setDest(d);
            });
            this.el(".upload-start-btn").focus();
        },

        close: function () {
            clearTimeout(this.closeTimer);
            this.state = null;
            this.items = [];
            this.batch = null;
            document.getElementById("upload-modal").hidden = true;
        },

        // addItems adds items to the list. An item whose name is already in
        // the list replaces the old one.
        addItems: function (items, quiet) {
            if (this.state !== "edit") {
                this.notice = "Files cannot be added after the upload has started.";
                this.render();
                return;
            }
            var replaced = [];
            for (var i = 0; i < items.length; i++) {
                var item = items[i];
                item.conflict = null;
                if (item.status === "ready") item.action = "upload";
                var found = false;
                for (var j = 0; j < this.items.length; j++) {
                    if (this.items[j].name === item.name) {
                        this.items[j] = item;
                        replaced.push(item.name);
                        found = true;
                        break;
                    }
                }
                if (!found) this.items.push(item);
            }
            if (this.entries) markConflicts(this.items, this.entries);
            if (!quiet) {
                this.notice = replaced.length > 0 ? "Replaced " + replaced.join(", ") + " in the list." : "";
            }
            this.render();
        },

        addFiles: function (files) {
            this.addItems(makeItems(files));
        },

        removeItem: function (index) {
            this.items.splice(index, 1);
            this.notice = "";
            this.render();
        },

        // setDest chooses the destination and checks the names against its
        // listing.
        setDest: function (path) {
            var self = this;
            this.dest = path;
            this.entries = null;
            var seq = ++this.entriesSeq;
            this.render();
            this.markDestRow();
            fetchDirEntries(path).then(function (entries) {
                if (seq !== self.entriesSeq || self.state !== "edit") return;
                if (entries === null) {
                    self.notice = "The folder " + destLabel(path) + " no longer exists.";
                    self.entries = {};
                } else {
                    self.entries = entries;
                }
                markConflicts(self.items, self.entries);
                self.render();
            });
        },

        sendableCount: function () {
            var n = 0;
            for (var i = 0; i < this.items.length; i++) {
                if (this.items[i].status === "ready" && this.items[i].action !== "skip") n++;
            }
            return n;
        },

        // start checks the names against a fresh listing of the destination
        // and sends the files. When new files with the same names appeared
        // since the list was shown, it asks again instead of sending.
        start: function () {
            var self = this;
            if (this.state !== "edit" || this.dest === null || this.checking) return;
            if (this.sendableCount() === 0) return;
            var dest = this.dest;
            this.checking = true;
            this.render();
            fetchDirEntries(dest).then(function (entries) {
                self.checking = false;
                if (self.state !== "edit" || self.dest !== dest) {
                    self.render();
                    return;
                }
                if (entries === null) {
                    self.notice = "The folder " + destLabel(dest) + " no longer exists. Choose another destination.";
                    self.render();
                    return;
                }
                self.entries = entries;
                if (markConflicts(self.items, entries) > 0) {
                    self.notice = "Files with the same names appeared in " + destLabel(dest) + ". Choose how to handle them.";
                    self.render();
                    return;
                }
                var toSend = [];
                for (var i = 0; i < self.items.length; i++) {
                    var item = self.items[i];
                    if (item.status !== "ready") continue;
                    if (item.action === "skip") {
                        item.status = "skipped";
                    } else {
                        toSend.push(item);
                    }
                }
                self.state = "busy";
                self.notice = "";
                self.batch = new UploadBatch(dest, toSend, {
                    onUpdate: function () { self.render(); },
                    onDone: function (batch) { self.finished(batch); }
                });
                self.render();
                UploadQueue.enqueue(self.batch);
            });
        },

        finished: function (batch) {
            var self = this;
            if (this.batch !== batch) return;
            this.state = "done";
            var sent = batch.items.length;
            var allDone = this.items.every(function (item) {
                return item.status === "done" || item.status === "skipped";
            });
            this.render();
            if (allDone) {
                if (sent > 0) {
                    showToast("Uploaded " + sent + (sent === 1 ? " file" : " files") + " to " + destLabel(batch.dest));
                }
                this.closeTimer = setTimeout(function () {
                    if (self.batch === batch) self.close();
                }, 700);
            }
        },

        abort: function () {
            var batch = this.batch;
            if (!batch) return;
            UploadQueue.abort(function (item) { return item.batch === batch; });
        },

        // chooseAgain returns the files that got 409 to the list so that
        // the user can choose again how to handle them.
        chooseAgain: function () {
            var again = this.items.filter(function (item) { return item.status === "conflict"; });
            for (var i = 0; i < again.length; i++) {
                again[i].status = "ready";
                again[i].action = "upload";
                again[i].conflict = null;
                again[i].error = "";
                again[i].batch = null;
            }
            this.items = again;
            this.batch = null;
            this.state = "edit";
            this.notice = "";
            this.reason = "Files with the same names appeared during the upload.";
            this.setDest(this.dest);
        },

        // ---- rendering ----
        render: function () {
            if (!this.isOpen()) return;
            var edit = this.state === "edit";
            this.el(".upload-dialog-reason").textContent = this.reason;
            this.el(".upload-file-count").textContent = String(this.items.length);

            // Bulk choice for two or more conflicts.
            var conflicts = edit ? this.items.filter(function (item) {
                return item.conflict && item.status === "ready";
            }) : [];
            var bulk = this.el(".upload-bulk");
            bulk.hidden = conflicts.length < 2;
            this.el(".upload-bulk-count").textContent = String(conflicts.length);

            var list = this.el(".upload-file-list");
            list.textContent = "";
            if (this.items.length === 0) {
                var empty = document.createElement("li");
                empty.className = "upload-file-empty";
                empty.textContent = "No files. Drop files here or choose files.";
                list.appendChild(empty);
            }
            for (var i = 0; i < this.items.length; i++) {
                list.appendChild(this.renderItem(this.items[i], i, edit));
            }

            this.el(".upload-dropzone").classList.toggle("disabled", !edit);
            this.el(".upload-choose-btn").disabled = !edit;

            var path = this.el(".upload-dest-path");
            path.textContent = this.dest === null ? "\u2026" : destLabel(this.dest);
            path.classList.toggle("not-top", this.dest !== null && this.dest !== "");

            var notice = this.el(".upload-dialog-notice");
            notice.textContent = this.notice;
            notice.hidden = this.notice === "";

            var summary = this.el(".upload-dialog-summary");
            var startBtn = this.el(".upload-start-btn");
            var cancelBtn = this.el(".upload-cancel-btn");
            var againBtn = this.el(".upload-again-btn");
            var count = this.sendableCount();
            againBtn.hidden = true;
            if (edit) {
                summary.textContent = this.checking ? "Checking the destination\u2026" : "";
                startBtn.hidden = false;
                startBtn.textContent = "Upload (" + count + ")";
                startBtn.disabled = count === 0 || this.dest === null || this.entries === null || this.checking;
                cancelBtn.textContent = "Cancel";
            } else if (this.state === "busy") {
                var sent = this.batch ? this.batch.items.length : 0;
                var left = this.batch ? this.batch.remaining : 0;
                summary.textContent = "Uploading " + Math.min(sent - left + 1, sent) + " of " + sent + "\u2026";
                startBtn.hidden = true;
                cancelBtn.textContent = "Abort";
            } else {
                var c = { done: 0, failed: 0, other: 0 };
                var again = 0;
                this.items.forEach(function (item) {
                    if (item.status === "done") c.done++;
                    else if (isFailure(item)) c.failed++;
                    if (item.status === "conflict") again++;
                });
                summary.textContent = "Uploaded " + c.done + (c.failed > 0 ? ", not uploaded " + c.failed : "");
                startBtn.hidden = true;
                cancelBtn.textContent = "Close";
                if (again > 0) {
                    againBtn.hidden = false;
                    againBtn.textContent = "Choose again (" + again + ")";
                }
            }
        },

        renderItem: function (item, index, edit) {
            var self = this;
            var li = document.createElement("li");
            li.className = "upload-file-row status-" + item.status + (item.conflict ? " has-conflict" : "");
            var name = document.createElement("span");
            name.className = "upload-file-name";
            name.textContent = item.name;
            name.title = item.name;
            li.appendChild(name);
            var size = document.createElement("span");
            size.className = "upload-file-size";
            size.textContent = formatSize(item.size);
            li.appendChild(size);
            if (edit) {
                var rm = document.createElement("button");
                rm.className = "upload-file-remove";
                rm.textContent = "\u2715";
                rm.title = "Remove from the list";
                rm.setAttribute("aria-label", "Remove " + item.name + " from the list");
                rm.addEventListener("click", function () { self.removeItem(index); });
                li.appendChild(rm);
            } else {
                li.appendChild(document.createElement("span"));
            }

            var note = document.createElement("div");
            note.className = "upload-file-note";
            if (edit && item.status === "ready" && item.conflict) {
                note.classList.add("warn");
                note.appendChild(document.createTextNode(item.conflict === "dir" ?
                    "A folder with this name exists: " : "A file with this name exists: "));
                var select = document.createElement("select");
                select.className = "upload-conflict-select";
                select.setAttribute("aria-label", "How to handle " + item.name);
                var options = item.conflict === "dir" ?
                    [["rename", "Rename"], ["skip", "Skip"]] :
                    [["rename", "Rename"], ["overwrite", "Overwrite"], ["skip", "Skip"]];
                options.forEach(function (o) {
                    var opt = document.createElement("option");
                    opt.value = o[0];
                    opt.textContent = o[1];
                    if (item.action === o[0]) opt.selected = true;
                    select.appendChild(opt);
                });
                select.addEventListener("change", function () {
                    item.action = select.value;
                    self.render();
                });
                note.appendChild(select);
            } else if (edit && item.status === "ready") {
                note.textContent = "";
            } else {
                note.textContent = itemStatusText(item, false);
                if (item.status === "done") note.classList.add("ok");
                else if (isFailure(item)) note.classList.add(item.status === "failed" ? "bad" : "warn");
            }
            if (note.textContent !== "" || note.firstChild) li.appendChild(note);

            if (item.status === "sending" || (item.status === "done" && !edit)) {
                var bar = document.createElement("div");
                bar.className = "upload-progress";
                var fill = document.createElement("i");
                fill.style.width = Math.round((item.status === "done" ? 1 : item.progress) * 100) + "%";
                bar.appendChild(fill);
                li.appendChild(bar);
            }
            return li;
        },

        applyBulk: function (action) {
            for (var i = 0; i < this.items.length; i++) {
                var item = this.items[i];
                if (!item.conflict || item.status !== "ready") continue;
                if (action === "overwrite" && item.conflict === "dir") continue;
                item.action = action;
            }
            this.render();
        },

        // ---- destination tree ----
        initDestTree: function (dest) {
            var tree = this.el(".upload-dest-tree");
            tree.textContent = "";
            var root = this.makeDestNode("", "/ (top)", 0);
            tree.appendChild(root);
            this.expandDestTo(dest);
        },

        makeDestNode: function (path, name, level) {
            var self = this;
            var li = document.createElement("li");
            li.setAttribute("data-path", path);
            li.setAttribute("data-level", String(level));
            var row = document.createElement("div");
            row.className = "upload-dest-row";
            row.setAttribute("data-path", path);
            row.setAttribute("tabindex", "0");
            row.style.paddingLeft = (4 + level * 16) + "px";
            var twisty = document.createElement("span");
            twisty.className = "upload-dest-twisty";
            twisty.textContent = "\u25B8";
            twisty.addEventListener("click", function (e) {
                e.stopPropagation();
                if (self.state !== "edit") return;
                if (li.getAttribute("data-opened") === "true") {
                    self.collapseDestNode(li);
                } else {
                    self.expandDestNode(li);
                }
            });
            row.appendChild(twisty);
            var icon = document.createElement("img");
            icon.className = "icon";
            icon.src = "/assets/icons/folder.svg";
            icon.alt = "";
            row.appendChild(icon);
            var label = document.createElement("span");
            label.className = "name";
            label.textContent = name;
            row.appendChild(label);
            function choose() {
                if (self.state !== "edit") return;
                self.setDest(path);
                self.expandDestNode(li);
            }
            row.addEventListener("click", choose);
            row.addEventListener("keydown", function (e) {
                if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    choose();
                }
            });
            li.appendChild(row);
            return li;
        },

        expandDestNode: function (li) {
            var self = this;
            if (li.getAttribute("data-opened") === "true") {
                return li._loaded || Promise.resolve();
            }
            li.setAttribute("data-opened", "true");
            li.firstElementChild.querySelector(".upload-dest-twisty").textContent = "\u25BE";
            var path = li.getAttribute("data-path");
            var level = parseInt(li.getAttribute("data-level"), 10) || 0;
            var ul = document.createElement("ul");
            li.appendChild(ul);
            li._loaded = fetch("/api/lsdir/" + encodePath(path), { cache: "no-store" })
                .then(function (r) { return r.ok ? r.json() : []; })
                .then(function (entries) {
                    ul.textContent = "";
                    for (var i = 0; i < entries.length; i++) {
                        if (entries[i].type !== "dir") continue;
                        ul.appendChild(self.makeDestNode(entries[i].path, entries[i].name, level + 1));
                    }
                    self.markDestRow();
                })
                .catch(function () {});
            return li._loaded;
        },

        collapseDestNode: function (li) {
            li.setAttribute("data-opened", "false");
            li.firstElementChild.querySelector(".upload-dest-twisty").textContent = "\u25B8";
            var ul = li.querySelector("ul");
            if (ul) ul.remove();
            li._loaded = null;
        },

        findDestNode: function (path) {
            return document.querySelector('#upload-modal .upload-dest-tree li[data-path="' + CSS.escape(path) + '"]');
        },

        expandDestTo: function (path) {
            var self = this;
            var chain = this.expandDestNode(this.findDestNode(""));
            if (path !== "") {
                var parts = path.split("/");
                parts.forEach(function (_, i) {
                    var p = parts.slice(0, i + 1).join("/");
                    chain = chain.then(function () {
                        var li = self.findDestNode(p);
                        return li ? self.expandDestNode(li) : undefined;
                    });
                });
            }
            return chain.then(function () { self.markDestRow(true); });
        },

        markDestRow: function (scroll) {
            var rows = document.querySelectorAll("#upload-modal .upload-dest-row");
            for (var i = 0; i < rows.length; i++) {
                var selected = rows[i].getAttribute("data-path") === this.dest;
                rows[i].classList.toggle("selected", selected);
                if (selected && scroll) rows[i].scrollIntoView({ block: "nearest" });
            }
        },

        setupEvents: function () {
            var self = this;
            this.el(".upload-start-btn").addEventListener("click", function () { self.start(); });
            this.el(".upload-cancel-btn").addEventListener("click", function () {
                if (self.state === "busy") self.abort();
                else self.close();
            });
            this.el(".upload-again-btn").addEventListener("click", function () { self.chooseAgain(); });
            var input = this.el(".upload-file-input");
            this.el(".upload-choose-btn").addEventListener("click", function () { input.click(); });
            input.addEventListener("change", function () {
                if (input.files && input.files.length > 0) self.addFiles(input.files);
                input.value = "";
            });
            var bulk = this.el(".upload-bulk-select");
            bulk.addEventListener("change", function () {
                if (bulk.value) self.applyBulk(bulk.value);
                bulk.value = "";
            });
            document.addEventListener("keydown", function (e) {
                if (e.key !== "Escape" || !self.isOpen()) return;
                if (self.state === "edit" || self.state === "done") self.close();
            });
        }
    };

    // ---- Drag and drop ----
    var DragState = {
        active: false,
        depth: 0,
        lastEvent: 0,    // time of the last dragenter or dragover
        internal: false, // a drag that started inside the page (an image)
        springPath: null,
        springTimer: null
    };

    function isFileDrag(e) {
        if (DragState.internal) return false;
        var dt = e.dataTransfer;
        if (!dt || !dt.types) return false;
        for (var i = 0; i < dt.types.length; i++) {
            if (dt.types[i] === "Files") return true;
        }
        return false;
    }

    // collectDroppedFiles reads the files of a drop. It must run inside the
    // drop handler: the items cannot be read after it returns. Folders are
    // left out and returned by name.
    function collectDroppedFiles(dt) {
        var files = [], folders = [];
        var items = dt.items;
        if (items && items.length > 0) {
            for (var i = 0; i < items.length; i++) {
                if (items[i].kind !== "file") continue;
                var entry = typeof items[i].webkitGetAsEntry === "function" ? items[i].webkitGetAsEntry() : null;
                var file = items[i].getAsFile();
                // A null entry (for example a File added by script) is a file.
                if (entry && entry.isDirectory) {
                    folders.push(entry.name || (file && file.name) || "folder");
                    continue;
                }
                if (file) files.push(file);
            }
        } else if (dt.files) {
            for (var j = 0; j < dt.files.length; j++) files.push(dt.files[j]);
        }
        return { files: files, folders: folders };
    }

    // dropTargetOf tells where a drag or drop happens: the dialog, a tree
    // row (its directory, or the directory of a file), the blank part of the
    // tree (the top), the window area, or elsewhere.
    function dropTargetOf(el) {
        if (el && el.nodeType !== 1) el = el.parentNode;
        if (!el || !el.closest) return { kind: "none" };
        if (el.closest("#upload-modal")) return { kind: "dialog" };
        if (el.closest("#sidebar")) {
            var row = el.closest("#file-tree .dir-entry");
            if (!row) return { kind: "tree", dest: "", source: null, row: null };
            var path = row.getAttribute("data-path");
            if (row.getAttribute("data-type") === "dir") {
                return { kind: "tree", dest: path, source: null, row: row };
            }
            return { kind: "tree", dest: parentPath(path), source: path, row: row };
        }
        if (el.closest("#main")) return { kind: "main" };
        return { kind: "none" };
    }

    function cancelSpringLoad() {
        clearTimeout(DragState.springTimer);
        DragState.springTimer = null;
        DragState.springPath = null;
    }

    // springLoad expands a collapsed directory when a file drag rests on
    // its row for SPRING_LOAD_DELAY. Moving to another row cancels it.
    function springLoad(row) {
        var path = null;
        if (row && row.getAttribute("data-type") === "dir" &&
            row.parentNode.getAttribute("data-opened") !== "true") {
            path = row.getAttribute("data-path");
        }
        if (path === DragState.springPath) return;
        cancelSpringLoad();
        if (path === null) return;
        DragState.springPath = path;
        DragState.springTimer = setTimeout(function () {
            DragState.springTimer = null;
            DragState.springPath = null;
            var li = findTreeLi(path);
            if (li && li.getAttribute("data-opened") !== "true") {
                expandDir(li, path, parseInt(li.getAttribute("data-level"), 10) || 0);
            }
        }, SPRING_LOAD_DELAY);
    }

    function showDropLabel(dest) {
        var label = document.getElementById("upload-drop-label");
        var sidebar = document.getElementById("sidebar");
        if (!label || !sidebar) return;
        var rect = sidebar.getBoundingClientRect();
        label.style.left = (rect.left + 6) + "px";
        label.style.width = Math.max(0, rect.width - 12) + "px";
        label.style.top = (rect.bottom - 6) + "px";
        label.textContent = "Upload to " + destLabel(dest);
        label.hidden = false;
    }

    function hideDropLabel() {
        var label = document.getElementById("upload-drop-label");
        if (label) label.hidden = true;
    }

    function beginFileDrag() {
        if (DragState.active) return;
        DragState.active = true;
        if (!UPLOAD_ENABLED) return;
        if (UploadDialog.isOpen()) {
            var modal = document.getElementById("upload-modal");
            modal.classList.add("dragging");
            modal.querySelector(".upload-modal-drop-hint").textContent = UploadDialog.state === "edit" ?
                "Drop to add the files to the list" :
                "Files cannot be added after the upload has started";
            return;
        }
        document.getElementById("upload-drop-overlay").classList.add("visible");
    }

    function endFileDrag() {
        DragState.active = false;
        DragState.depth = 0;
        cancelSpringLoad();
        if (!UPLOAD_ENABLED) return;
        var overlay = document.getElementById("upload-drop-overlay");
        if (overlay) overlay.classList.remove("visible", "active");
        var modal = document.getElementById("upload-modal");
        if (modal) modal.classList.remove("dragging");
        if (TreeMarks.dropDest !== null || TreeMarks.dropSource !== null) {
            TreeMarks.dropDest = null;
            TreeMarks.dropSource = null;
            refreshTreeMarks();
        }
        hideDropLabel();
    }

    // trackDragTarget shows where a drop would go while a file is dragged.
    function trackDragTarget(e) {
        if (!UPLOAD_ENABLED) {
            e.dataTransfer.dropEffect = "copy";
            return;
        }
        var target = UploadDialog.isOpen() ? { kind: "dialog" } : dropTargetOf(e.target);
        var overlay = document.getElementById("upload-drop-overlay");
        overlay.classList.toggle("active", target.kind === "main");
        var dest = target.kind === "tree" ? target.dest : null;
        var source = target.kind === "tree" ? target.source : null;
        if (dest !== TreeMarks.dropDest || source !== TreeMarks.dropSource) {
            TreeMarks.dropDest = dest;
            TreeMarks.dropSource = source;
            refreshTreeMarks();
        }
        if (target.kind === "tree") {
            showDropLabel(target.dest);
            springLoad(target.row);
        } else {
            hideDropLabel();
            cancelSpringLoad();
        }
        var accepts = target.kind === "tree" || target.kind === "main" ||
            (target.kind === "dialog" && UploadDialog.state === "edit");
        e.dataTransfer.dropEffect = accepts ? "copy" : "none";
    }

    // handleFileDrop acts on dropped files according to where they landed.
    function handleFileDrop(collected, target) {
        if (!UPLOAD_ENABLED) {
            showToast("Upload is disabled (it can be enabled when catscope starts)", "info");
            return;
        }
        if (collected.folders.length > 0) {
            showToast("Folders cannot be uploaded (" + collected.folders.join(", ") + ")", "warning");
        }
        if (UploadDialog.isOpen()) {
            // While the dialog is open, a drop anywhere adds to its list.
            if (collected.files.length > 0 || UploadDialog.state !== "edit") {
                UploadDialog.addFiles(collected.files);
            }
            return;
        }
        if (collected.files.length === 0) return;
        if (target.kind === "tree") {
            uploadToTree(collected.files, target.dest);
        } else if (target.kind === "main") {
            UploadDialog.open(makeItems(collected.files), null);
        }
    }

    function setupFileDrop() {
        // A drag that starts inside the page (an image in a window) is not
        // an upload.
        document.addEventListener("dragstart", function () { DragState.internal = true; }, true);
        document.addEventListener("dragend", function () {
            DragState.internal = false;
            endFileDrag();
        }, true);

        document.addEventListener("dragenter", function (e) {
            if (!isFileDrag(e)) return;
            e.preventDefault();
            DragState.lastEvent = Date.now();
            DragState.depth++;
            beginFileDrag();
            trackDragTarget(e);
        });
        document.addEventListener("dragover", function (e) {
            if (!isFileDrag(e)) return;
            // Cancelling dragover also stops the browser from opening the
            // file in place of the page.
            e.preventDefault();
            DragState.lastEvent = Date.now();
            beginFileDrag();
            trackDragTarget(e);
        });
        document.addEventListener("dragleave", function (e) {
            if (!isFileDrag(e)) return;
            DragState.depth--;
            if (DragState.depth <= 0) endFileDrag();
        });
        document.addEventListener("drop", function (e) {
            if (!isFileDrag(e)) return;
            e.preventDefault();
            var collected = collectDroppedFiles(e.dataTransfer);
            var target = dropTargetOf(e.target);
            endFileDrag();
            handleFileDrop(collected, target);
        });
        // No mouse events reach the page during a drag, while dragover
        // repeats even when the pointer rests. A mousemove long after the
        // last dragover means that the drag ended without a dragleave (the
        // rows under it were re-rendered). The delay ignores the synthetic
        // mousemove a browser may send after a layout change.
        document.addEventListener("mousemove", function () {
            if (DragState.active && Date.now() - DragState.lastEvent > 1000) endFileDrag();
        });
    }

    // attachIframeDropGuard lets same-origin preview iframes (text and
    // rendered views) take part in file drops: a drag that enters the page
    // directly over an iframe shows the overlay, and a drop inside it does
    // not open the file in the iframe. PDF iframes cannot be reached.
    function attachIframeDropGuard(iframe) {
        try {
            var doc = iframe.contentDocument;
            if (!doc || doc.documentElement.getAttribute("data-catscope-drop-guard") === "true") return;
            doc.documentElement.setAttribute("data-catscope-drop-guard", "true");
            ["dragenter", "dragover", "drop"].forEach(function (type) {
                doc.addEventListener(type, function (e) {
                    if (!isFileDrag(e)) return;
                    e.preventDefault();
                    if (type === "drop") {
                        var collected = collectDroppedFiles(e.dataTransfer);
                        endFileDrag();
                        handleFileDrop(collected, { kind: "main" });
                        return;
                    }
                    beginFileDrag();
                    if (UPLOAD_ENABLED && !UploadDialog.isOpen()) {
                        document.getElementById("upload-drop-overlay").classList.add("active");
                    }
                    e.dataTransfer.dropEffect = "copy";
                });
            });
        } catch (_) {
            // Not same-origin or not loaded: nothing to guard.
        }
    }

    // ---- Init ----
    document.addEventListener("DOMContentLoaded", function () {
        var fileTree = document.getElementById("file-tree");
        loadDirectory("", fileTree, 0);
        DirWatcher.add("", fileTree, 0);
        WS.connect();

        // Font selector
        var fontSelector = document.getElementById("font-selector");
        var savedFont = getSelectedFont();
        fontSelector.value = savedFont;
        applyFont(savedFont);
        fontSelector.addEventListener("change", function () {
            applyFont(fontSelector.value);
        });

        // Window management buttons
        document.getElementById("tile-btn").addEventListener("click", function () {
            WindowManager.tileWindows();
        });
        document.getElementById("close-all-btn").addEventListener("click", function () {
            WindowManager.closeAll();
        });

        // Grid snap toggle
        var gridToggle = document.getElementById("grid-snap-btn");
        var mainEl = document.getElementById("main");
        mainEl.classList.add("grid-active");
        gridToggle.addEventListener("click", function () {
            gridSnapEnabled = !gridSnapEnabled;
            gridToggle.classList.toggle("active", gridSnapEnabled);
            mainEl.classList.toggle("grid-active", gridSnapEnabled);
        });

        // Sidebar resize
        var sidebarResizeHandle = document.getElementById("sidebar-resize-handle");
        var sidebar = document.getElementById("sidebar");
        sidebarResizeHandle.addEventListener("pointerdown", function (e) {
            e.preventDefault();
            sidebarResizeHandle.setPointerCapture(e.pointerId);
            sidebarResizeHandle.classList.add("active");
            var startX = e.clientX;
            var origW = sidebar.offsetWidth;
            function onMove(e) {
                var w = Math.min(600, Math.max(150, origW + e.clientX - startX));
                sidebar.style.width = w + "px";
            }
            function onUp(e) {
                sidebarResizeHandle.releasePointerCapture(e.pointerId);
                sidebarResizeHandle.classList.remove("active");
                sidebarResizeHandle.removeEventListener("pointermove", onMove);
                sidebarResizeHandle.removeEventListener("pointerup", onUp);
            }
            sidebarResizeHandle.addEventListener("pointermove", onMove);
            sidebarResizeHandle.addEventListener("pointerup", onUp);
        });

        // File upload by drag and drop, the header button and the dialog.
        // Drops are handled even when upload is disabled, so that a dropped
        // file never replaces the page.
        setupFileDrop();
        if (UPLOAD_ENABLED) {
            UploadDialog.setupEvents();
            document.getElementById("upload-btn").addEventListener("click", function () {
                UploadDialog.open([], null);
            });
        }

        var logoutBtn = document.getElementById("logout-btn");
        if (logoutBtn) {
            logoutBtn.addEventListener("click", function () {
                fetch("/logout", { method: "POST" }).then(function () {
                    window.location.href = "/login";
                });
            });
        }
    });
})();
