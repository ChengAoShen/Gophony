// Gophony bridge.
//
// Runs before YouTube Music's own scripts, in the top frame of the main
// window. It does three things:
//
//  1. Takes over navigator.mediaSession, so that YouTube Music's track
//     metadata and its own next/previous handlers reach the Go side instead
//     of a second, competing "Now Playing" entry from the web view.
//  2. Reports the player's state to Go (Bridge.Report) when it changes,
//     and once a second while playing.
//  3. Exposes window.__gophony, the commands Go runs with Page.Eval.
//  4. Asks YouTube Music for everything in the app's language
//     (window.__gophonyHL), as the app's own pages are, not the account's:
//     in English, YouTube Music gives many Chinese artists a Latin name.
//
// It never uses innerHTML: YouTube enforces Trusted Types.
(() => {
  "use strict";
  if (location.hostname !== "music.youtube.com" || window.__gophony) return;

  // ---- 0. The app's language ------------------------------------------
  // The page's requests to YouTube Music's API carry the language to answer
  // in, the account's; the queue, the player bar and the track's metadata
  // come in it. Each is sent in the app's instead.
  const realFetch = window.fetch;
  const withLang = (body) => {
    const hl = window.__gophonyHL;
    if (!hl || typeof body !== "string") return null;
    try {
      const j = JSON.parse(body);
      const client = j && j.context && j.context.client;
      if (!client || client.hl === hl) return null;
      client.hl = hl;
      return JSON.stringify(j);
    } catch (_) {
      return null;
    }
  };
  window.fetch = function (input, init) {
    try {
      const url = typeof input === "string" ? input : input instanceof URL ? input.href : input && input.url;
      if (url && url.includes("/youtubei/v1/")) {
        if (init && init.body !== undefined) {
          const body = withLang(init.body);
          if (body) init = Object.assign({}, init, { body });
        } else if (input instanceof Request && input.method === "POST") {
          return input.clone().text().then((text) => {
            const body = withLang(text);
            return realFetch.call(window, body ? new Request(input, { body }) : input);
          });
        }
      }
    } catch (_) {}
    return realFetch.call(this, input, init);
  };

  // ---- 1. Media Session shim ------------------------------------------
  const handlers = Object.create(null);
  let metadata = null;
  // On macOS the web view registers its own "Now Playing" entry whatever
  // the page does, so there the shim passes everything on to it and Go adds
  // none of its own: one entry, with YouTube Music's metadata and handlers.
  const real = window.__gophonyNativeSession ? navigator.mediaSession : null;
  const pass = (fn) => { if (real) { try { fn(real); } catch (_) {} } };
  let state = "none";
  const shim = {
    get metadata() { return metadata; },
    set metadata(m) { metadata = m; pass((r) => { r.metadata = m; }); schedule(); },
    get playbackState() { return state; },
    set playbackState(v) { state = v; pass((r) => { r.playbackState = v; }); },
    setActionHandler(action, fn) { handlers[action] = fn || null; pass((r) => r.setActionHandler(action, fn)); },
    setPositionState(p) { pass((r) => r.setPositionState(p)); },
    setCameraActive() {},
    setMicrophoneActive() {},
  };
  try {
    Object.defineProperty(navigator, "mediaSession", { value: shim, configurable: true });
  } catch (_) { /* keep the web view's own */ }

  // ---- helpers ----------------------------------------------------------
  const $ = (sel, root = document) => root.querySelector(sel);
  const player = () => $("#movie_player");
  const video = () => $("video");
  const bar = () => $("ytmusic-player-bar");

  function click(...selectors) {
    for (const sel of selectors) {
      const el = $(sel);
      if (el) { el.click(); return true; }
    }
    return false;
  }

  function bestArtwork(md) {
    const list = (md && md.artwork) || [];
    let best = "", area = -1;
    for (const a of list) {
      const [w, h] = String(a.sizes || "0x0").split("x").map(Number);
      if (w * h > area) { area = w * h; best = a.src; }
    }
    if (!best) {
      const img = $("ytmusic-player-bar .image");
      best = (img && img.src) || "";
    }
    // Ask Google's image server for a crisp, square 544px cover.
    return best.replace(/=w\d+-h\d+[^&?#]*$/, "=w544-h544-l90-rj");
  }

  function likeStatus() {
    const r = $("ytmusic-player-bar ytmusic-like-button-renderer");
    return (r && r.getAttribute("like-status")) || "INDIFFERENT";
  }

  // artistId is the channel of the song's (first) artist, as the page's
  // player bar links it.
  function artistId() {
    for (const a of document.querySelectorAll("ytmusic-player-bar .byline a")) {
      const m = /channel\/(UC[\w-]+)/.exec(a.getAttribute("href") || "");
      if (m) return m[1];
    }
    return "";
  }

  function videoId() {
    try {
      const p = player();
      const d = p && p.getVideoData && p.getVideoData();
      if (d && d.video_id) return d.video_id;
    } catch (_) {}
    return new URL(location.href).searchParams.get("v") || "";
  }

  function read() {
    const v = video();
    const md = metadata;
    const b = bar();
    const title = (md && md.title) || (b && $(".title", b)?.textContent?.trim()) || "";
    const artist = (md && md.artist) || "";
    const mp = player();
    const ad = !!(b && b.hasAttribute("is-advertisement")) ||
      !!(mp && (mp.classList.contains("ad-showing") || mp.classList.contains("ad-interrupting")));
    return {
      videoId: videoId(),
      title,
      artist,
      artistId: artistId(),
      album: (md && md.album) || "",
      artwork: bestArtwork(md),
      // Playing is what the user asked for; buffering says whether the
      // position is moving, so that the play button does not flicker while
      // the next bytes load.
      playing: !!(v && !v.paused && !v.ended),
      buffering: !!(v && !v.paused && !v.ended && v.readyState < 3),
      // Whether the stream has a picture: songs with no music video play
      // audio only, and the page then shows a still in an element of its
      // own, which Video mode would leave black.
      hasVideo: !!(v && v.videoWidth > 0 && v.videoHeight > 0),
      // When currentTime was read, so the app can place the position on
      // its own clock without the trip through the bridge.
      at: Date.now(),
      position: v ? v.currentTime || 0 : 0,
      duration: v && isFinite(v.duration) ? v.duration : 0,
      volume: v ? Math.round(v.volume * 100) : 100,
      muted: !!(v && v.muted),
      like: likeStatus(),
      ad,
      hasNext: !!handlers.nexttrack || !!$("ytmusic-player-bar .next-button"),
      hasPrevious: !!handlers.previoustrack || !!$("ytmusic-player-bar .previous-button"),
    };
  }

  // ---- 2. Reporting -----------------------------------------------------
  let last = "", lastSent = 0, pending = false;
  function send(force) {
    pending = false;
    if (!window.mygo || !window.mygo.call) return;
    const s = read();
    if (!s.title && !s.videoId) return;
    // Compare without position: position alone changes every frame.
    const key = JSON.stringify({ ...s, at: 0, position: Math.floor(s.position / 15) });
    const now = Date.now();
    if (!force && key === last && now - lastSent < 1000) return;
    last = key; lastSent = now;
    window.mygo.call("Bridge.Report", s).catch(() => {});
  }
  function schedule() {
    if (pending) return;
    pending = true;
    setTimeout(() => send(true), 60);
  }

  const mediaEvents = ["play", "playing", "waiting", "pause", "ended", "seeked", "resize",
    "loadedmetadata", "durationchange", "volumechange", "emptied"];
  let watched = null;
  let videoMode = false;
  // ---- equalizer ----------------------------------------------------------
  // Ten bands from 32 Hz to 16 kHz, shelving at the ends, after a preamp
  // and before a limiter that keeps boosts from clipping: Web Audio, over
  // the player's own <video>. Nothing touches the audio until the EQ is
  // first turned on; off, every band and the preamp are at 0 dB and the
  // limiter's ratio is 1, so the sound passes as it came.
  const EQ_FREQS = [32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000];
  let eq = null, eqWant = null;

  function eqFor(v) {
    if (!v) return null;
    if (eq && eq.video === v) return eq;
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return null;
    const ctx = (eq && eq.ctx) || new AC({ latencyHint: "playback" });
    let src;
    try { src = ctx.createMediaElementSource(v); } catch (_) { return null; }
    const pre = ctx.createGain();
    const bands = EQ_FREQS.map((f, i) => {
      const b = ctx.createBiquadFilter();
      b.type = i === 0 ? "lowshelf" : i === EQ_FREQS.length - 1 ? "highshelf" : "peaking";
      b.frequency.value = f;
      b.Q.value = 1.41;
      b.gain.value = 0;
      return b;
    });
    const lim = ctx.createDynamicsCompressor();
    lim.threshold.value = 0; lim.knee.value = 0; lim.ratio.value = 1;
    lim.attack.value = 0.003; lim.release.value = 0.25;
    let n = src;
    for (const node of [pre, ...bands, lim]) { n.connect(node); n = node; }
    n.connect(ctx.destination);
    const resume = () => { if (ctx.state !== "running") ctx.resume().catch(() => {}); };
    v.addEventListener("play", resume, { passive: true });
    resume();
    eq = { video: v, ctx, pre, bands, lim };
    return eq;
  }

  function applyEQ() {
    if (!eqWant || (!eqWant.enabled && !eq)) return;
    const g = eqFor(video());
    if (!g) return;
    const on = !!eqWant.enabled, t = g.ctx.currentTime;
    g.pre.gain.setTargetAtTime(on ? Math.pow(10, (eqWant.preamp || 0) / 20) : 1, t, 0.03);
    g.bands.forEach((b, i) => b.gain.setTargetAtTime(on ? (eqWant.gains[i] || 0) : 0, t, 0.03));
    g.lim.threshold.value = on ? -1 : 0;
    g.lim.ratio.value = on ? 20 : 1;
  }

  function applyVideoQuality() {
    const p = player();
    if (!p || !p.setPlaybackQualityRange) return;
    try {
      if (videoMode) {
        p.setPlaybackQualityRange("medium", "hd1080");
        if (p.setPlaybackQuality) p.setPlaybackQuality("auto");
      } else {
        // Nobody watches the hidden player: ask for the smallest video, which
        // saves bandwidth and power. Audio is a separate stream, unchanged.
        p.setPlaybackQualityRange("tiny", "tiny");
      }
    } catch (_) {}
  }

  // ---- diagnostics: what playback did, for the app's log -----------------
  // Playing above is only what was asked for; these say when nothing comes.
  const logAt = {};
  function dlog(kind, extra) {
    const now = Date.now();
    if (logAt[kind] && now - logAt[kind] < 5000) return;
    logAt[kind] = now;
    if (!window.mygo || !window.mygo.call) return;
    const v = video();
    const info = { vid: videoId() };
    if (v) {
      Object.assign(info, {
        t: Math.round(v.currentTime), paused: v.paused, ready: v.readyState, net: v.networkState,
        err: v.error ? v.error.code + ":" + (v.error.message || "") : "",
        ac: eq ? eq.ctx.state : "-",
      });
    }
    window.mygo.call("Bridge.Log", kind + " " + JSON.stringify(Object.assign(info, extra))).catch(() => {});
  }
  function pageError() {
    const el = $("yt-player-error-message-renderer") || $("ytmusic-player-error") || $(".ytp-error");
    return ((el && el.offsetParent !== null && el.innerText) || "").trim().slice(0, 200);
  }
  let lastT = -1, stuck = 0, lastErr = "";
  function watchdog() {
    const v = video();
    const e = pageError();
    if (e !== lastErr) { lastErr = e; if (e) dlog("page-error", { text: e }); }
    if (!v || v.paused || v.ended) { stuck = 0; lastT = -1; return; }
    if (v.currentTime === lastT) stuck++; else { stuck = 0; lastT = v.currentTime; }
    if (stuck === 8 || stuck === 30 || stuck === 120) dlog("stuck", { secs: stuck, text: e });
  }

  function watchVideo() {
    const v = video();
    if (!v || v === watched) return;
    watched = v;
    for (const e of ["error", "stalled", "emptied", "abort"]) v.addEventListener(e, () => dlog(e), { passive: true });
    for (const e of mediaEvents) v.addEventListener(e, schedule, { passive: true });
    v.addEventListener("loadedmetadata", applyVideoQuality, { passive: true });
    applyVideoQuality();
    applyEQ();
    schedule();
  }

  function watchBar() {
    const b = bar();
    if (!b || b.__gophonyObserved) return;
    b.__gophonyObserved = true;
    new MutationObserver(schedule).observe(b, {
      subtree: true, attributes: true,
      attributeFilter: ["like-status", "title", "src", "is-advertisement"],
    });
  }

  setInterval(() => {
    watchVideo();
    watchBar();
    watchdog();
    const v = video();
    if (v && !v.paused) send(false);
  }, 1000);

  // ---- 3. Commands -------------------------------------------------------
  function call(action, fallback) {
    const h = handlers[action];
    if (h) { try { h({ action }); return true; } catch (_) {} }
    return fallback();
  }

  // Waits for YouTube Music's configuration, which its scripts set as the
  // page loads.
  async function ready() {
    for (let i = 0; i < 300; i++) {
      const cfg = window.ytcfg;
      if (cfg && cfg.get && cfg.get("INNERTUBE_CONTEXT")) return cfg;
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error("YouTube Music did not load");
  }

  // The SAPISIDHASH header that signed-in requests carry.
  async function authorization() {
    const m = document.cookie.match(/(?:^|;\s*)(?:SAPISID|__Secure-3PAPISID)=([^;]+)/);
    if (!m) return "";
    const ts = Math.floor(Date.now() / 1000);
    const data = new TextEncoder().encode(`${ts} ${m[1]} ${location.origin}`);
    const sum = await crypto.subtle.digest("SHA-1", data);
    const hex = [...new Uint8Array(sum)].map((b) => b.toString(16).padStart(2, "0")).join("");
    return `SAPISIDHASH ${ts}_${hex}`;
  }

  window.__gophony = Object.freeze({
    // setEQ takes {enabled, gains: [10 dB], preamp: dB}, and reports
    // whether the audio goes through the equalizer.
    setEQ(cfg) {
      eqWant = cfg;
      applyEQ();
      return { active: !!eq, state: eq ? eq.ctx.state : "none" };
    },
    // setVideoMode switches between hidden audio-only mode (tiny video quality)
    // and embedded 16:9 MV theater mode (HD quality, official MV toggle).
    setVideoMode(on) {
      videoMode = !!on;
      document.documentElement.classList.toggle("gophony-video", videoMode);
      if (videoMode) {
        const pp = $("ytmusic-player-page");
        // The attribute was player-page-open_ once, and is player-page-open now.
        const open = pp && (pp.hasAttribute("player-page-open") || pp.hasAttribute("player-page-open_"));
        if (pp && !open) {
          click("ytmusic-player-bar .toggle-player-page-button", "ytmusic-player-bar");
        }
        // Switch YouTube Music's Song/Video toggle to Video when available.
        click(
          "ytmusic-av-toggle .video-button:not([aria-pressed='true'])",
          "ytmusic-av-toggle button.video-button",
          "#av-id .video-button",
        );
      } else {
        // Switch back to official Song audio when leaving Video mode.
        click(
          "ytmusic-av-toggle .song-button:not([aria-pressed='true'])",
          "ytmusic-av-toggle button.song-button",
          "#av-id .song-button",
        );
      }
      applyVideoQuality();
      window.dispatchEvent(new Event("resize"));
      setTimeout(() => window.dispatchEvent(new Event("resize")), 150);
    },
    play() {
      const v = video();
      if (v && v.paused) {
        call("play", () => click("#play-pause-button") || (v.play(), true));
      }
    },
    pause() {
      const v = video();
      if (v && !v.paused) {
        call("pause", () => click("#play-pause-button") || (v.pause(), true));
      }
    },
    playPause() {
      const v = video();
      if (!v || v.paused) this.play(); else this.pause();
    },
    next() {
      call("nexttrack", () => click("ytmusic-player-bar .next-button") ||
        (player()?.nextVideo?.(), true));
    },
    previous() {
      call("previoustrack", () => click("ytmusic-player-bar .previous-button") ||
        (player()?.previousVideo?.(), true));
    },
    seek(seconds) {
      const p = player();
      if (p && p.seekTo) p.seekTo(seconds, true);
      else if (video()) video().currentTime = seconds;
      schedule();
    },
    setVolume(percent) {
      const v = Math.max(0, Math.min(100, Math.round(percent)));
      const p = player();
      if (p && p.setVolume) { p.setVolume(v); if (v > 0 && p.unMute) p.unMute(); }
      else if (video()) video().volume = v / 100;
      // Keep YouTube Music's own volume slider in step.
      const slider = $("ytmusic-player-bar #volume-slider");
      if (slider) slider.value = v;
      schedule();
    },
    toggleLike() {
      click(
        "ytmusic-player-bar ytmusic-like-button-renderer #button-shape-like button",
        "ytmusic-player-bar ytmusic-like-button-renderer .like",
        "ytmusic-player-bar #like-button-renderer #button-shape-like button",
      );
      setTimeout(schedule, 300);
    },
    toggleDislike() {
      click(
        "ytmusic-player-bar ytmusic-like-button-renderer #button-shape-dislike button",
        "ytmusic-player-bar ytmusic-like-button-renderer .dislike",
      );
      setTimeout(schedule, 300);
    },
    focusSearch() {
      const box = $("ytmusic-search-box");
      const input = box && $("input", box);
      if (input) { input.focus(); input.select(); return; }
      if (box) box.click();
    },
    // Plays a watchEndpoint or watchPlaylistEndpoint through YouTube
    // Music's own router, so that its queue, radio and history follow.
    // (Not "play": an object literal keeps only the last of two keys, and
    // that would shadow the resume above.)
    playEndpoint(endpoint) {
      if (!endpoint) return;
      const app = $("ytmusic-app");
      if (!app) { location.assign("/watch?v=" + (endpoint.watchEndpoint?.videoId || "")); return; }
      app.dispatchEvent(new CustomEvent("yt-navigate", {
        bubbles: true, composed: true, detail: { endpoint },
      }));
    },
    // Calls YouTube Music's internal API as the page itself does, signed
    // in with the user's session. Returns the response as JSON text.
    // hl is the language to answer in, the app's: the page's own is
    // whatever YouTube Music picked, so shelves came back as "Listen again"
    // in the Chinese app.
    async api(endpoint, body, hl) {
      const cfg = await ready();
      const context = JSON.parse(JSON.stringify(cfg.get("INNERTUBE_CONTEXT") || {}));
      if (hl && context.client) context.client.hl = hl;
      const headers = {
        "Content-Type": "application/json",
        "X-Goog-Visitor-Id": cfg.get("VISITOR_DATA") || "",
        "X-Youtube-Client-Name": String(cfg.get("INNERTUBE_CONTEXT_CLIENT_NAME") || 67),
        "X-Youtube-Client-Version": cfg.get("INNERTUBE_CLIENT_VERSION") || "",
        "X-Origin": location.origin,
      };
      const auth = await authorization();
      if (auth) {
        headers.Authorization = auth;
        headers["X-Goog-AuthUser"] = String(cfg.get("SESSION_INDEX") || 0);
        // On a channel of the account (a brand account) rather than the
        // account itself: the requests act as that channel.
        const page = cfg.get("DELEGATED_SESSION_ID");
        if (page) headers["X-Goog-PageId"] = String(page);
      }
      const r = await fetch(`/youtubei/v1/${endpoint}?prettyPrint=false`, {
        method: "POST", credentials: "include", headers,
        body: JSON.stringify({ context, ...body }),
      });
      if (!r.ok) throw new Error(`${endpoint}: HTTP ${r.status}`);
      return await r.text();
    },
    // Whether the page is signed in, and as whom: the name, handle and
    // photo YouTube Music's own account menu shows.
    async account() {
      const cfg = await ready();
      const out = { loggedIn: !!cfg.get("LOGGED_IN") };
      if (!out.loggedIn) return out;
      try {
        const j = JSON.parse(await this.api("account/account_menu", {}));
        const h = j?.actions?.[0]?.openPopupAction?.popup?.multiPageMenuRenderer?.header?.activeAccountHeaderRenderer;
        const text = (t) => (t?.runs ? t.runs.map((r) => r.text).join("") : t?.simpleText || "");
        if (h) {
          const th = h.accountPhoto?.thumbnails || [];
          out.name = text(h.accountName);
          out.handle = text(h.channelHandle) || text(h.email);
          out.photo = th.length ? th[th.length - 1].url : "";
        }
      } catch (e) { /* signed in, but nameless for now */ }
      return out;
    },
    // Puts a song in the queue: next, after the one playing, or at the
    // end of what the user queued (before the autoplay suggestions). As
    // YouTube Music's own "Play next" and "Add to queue" do: the queue
    // entry comes from music/get_queue, into the queue's store. With
    // nothing playing, it plays.
    async queueAdd(videoId, next) {
      const q = $("ytmusic-player-queue");
      const st = q && q.getState && q.getState().queue;
      if (!st || !st.items.length) {
        this.playEndpoint({ watchEndpoint: { videoId } });
        return;
      }
      const r = JSON.parse(await this.api("music/get_queue", { videoIds: [videoId] }));
      const items = (r.queueDatas || []).map((d) => d.content).filter(Boolean);
      if (!items.length) return;
      const panel = (it) => it.playlistPanelVideoRenderer ||
        it.playlistPanelVideoWrapperRenderer?.primaryRenderer?.playlistPanelVideoRenderer;
      const at = st.items.findIndex((it) => panel(it)?.selected);
      q.dispatch({ type: "ADD_ITEMS", payload: {
        nextQueueItemId: st.nextQueueItemId,
        index: next ? at + 1 : st.items.length,
        items, shuffleEnabled: false, shouldAssignIds: true,
      } });
    },
    // The upcoming tracks, as the queue panel shows them. A track that is
    // both a song and a music video sits in the queue twice, in one
    // wrapper (the song and its "counterpart"), of which the panel shows
    // one: the one playing, else the one shown, else the first.
    queue() {
      const items = [...document.querySelectorAll("ytmusic-player-queue ytmusic-player-queue-item")];
      const chosen = new Map();
      const shown = (el) => !el.hidden && getComputedStyle(el).display !== "none" &&
        !el.closest("[hidden]");
      const playing = (el) => el.hasAttribute("selected") || !!(el.data && el.data.selected);
      for (const el of items) {
        const w = el.closest("ytmusic-playlist-panel-video-wrapper-renderer") || el;
        const cur = chosen.get(w);
        if (!cur || (!playing(cur) && (playing(el) || (!shown(cur) && shown(el))))) chosen.set(w, el);
      }
      return items.filter((el) => chosen.get(el.closest("ytmusic-playlist-panel-video-wrapper-renderer") || el) === el).map((el, i) => {
        const d = el.data || {};
        const runs = (t) => (t && t.runs ? t.runs.map((r) => r.text).join("") : "");
        const th = (d.thumbnail && d.thumbnail.thumbnails) || [];
        return {
          index: i,
          videoId: d.videoId || "",
          title: runs(d.title),
          artist: runs(d.shortBylineText),
          duration: runs(d.lengthText),
          thumb: th.length ? th[th.length - 1].url : "",
          selected: el.hasAttribute("selected") || !!d.selected,
          endpoint: d.navigationEndpoint ? JSON.stringify(d.navigationEndpoint) : "",
        };
      }).filter((q) => q.videoId);
    },
    home() { click("ytmusic-pivot-bar-item-renderer[tab-id='FEmusic_home']", "a[href='/']") || location.assign("/"); },
    state() { return read(); },
  });

  // In video mode the page can hold the keyboard (the video was clicked):
  // Space plays and pauses there too, once, as in the rest of the app.
  const videoSpace = (e) => {
    const t = e.target;
    const typing = t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
    if (e.key === " " && !e.repeat && !e.metaKey && !e.ctrlKey && !e.altKey && !typing &&
        document.documentElement.classList.contains("gophony-video")) {
      e.preventDefault();
      e.stopImmediatePropagation();
      window.__gophony.playPause();
    }
  };
  document.addEventListener("keydown", videoSpace, true);

  document.addEventListener("DOMContentLoaded", () => {
    document.documentElement.classList.add("gophony");
    watchVideo();
    watchBar();
  });
})();
