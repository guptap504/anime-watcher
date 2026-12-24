#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <locale.h>
#include <pthread.h>
#include <spawn.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>
#ifdef __APPLE__
#include <CoreGraphics/CoreGraphics.h>
#include <objc/message.h>
#include <objc/runtime.h>
#endif

extern char **environ;

static char *dup_slice(const uint8_t *ptr, size_t len) {
    char *s = (char *)malloc(len + 1);
    if (!s) return NULL;
    if (len > 0 && ptr) memcpy(s, ptr, len);
    s[len] = '\0';
    return s;
}

static char *escape_colons(const char *src) {
    if (!src) return NULL;
    size_t n = strlen(src);
    size_t extra = 0;
    for (size_t i = 0; i < n; i++) {
        if (src[i] == ':') extra++;
    }
    char *out = (char *)malloc(n + extra + 1);
    if (!out) return NULL;
    size_t j = 0;
    for (size_t i = 0; i < n; i++) {
        if (src[i] == ':') out[j++] = '\\';
        out[j++] = src[i];
    }
    out[j] = '\0';
    return out;
}

/* ---- Minimal ABI-stable libmpv declarations (mpv/client.h & mpv/render.h) ---- */

typedef struct mpv_handle mpv_handle;
typedef struct mpv_render_context mpv_render_context;

typedef enum {
    MPV_FORMAT_NONE = 0,
    MPV_FORMAT_STRING = 1,
    MPV_FORMAT_OSD_STRING = 2,
    MPV_FORMAT_FLAG = 3,
    MPV_FORMAT_INT64 = 4,
    MPV_FORMAT_DOUBLE = 5,
} mpv_format;

typedef enum {
    MPV_EVENT_NONE = 0,
    MPV_EVENT_SHUTDOWN = 1,
    MPV_EVENT_END_FILE = 7,
    MPV_EVENT_FILE_LOADED = 8,
    MPV_EVENT_PLAYBACK_RESTART = 21,
} mpv_event_id;

typedef struct {
    mpv_event_id event_id;
    int error;
    uint64_t reply_userdata;
    void *data;
} mpv_event;

typedef struct {
    int reason;
    int error;
} mpv_event_end_file;

typedef enum {
    MPV_RENDER_PARAM_INVALID = 0,
    MPV_RENDER_PARAM_API_TYPE = 1,
    MPV_RENDER_PARAM_SW_SIZE = 17,
    MPV_RENDER_PARAM_SW_FORMAT = 18,
    MPV_RENDER_PARAM_SW_STRIDE = 19,
    MPV_RENDER_PARAM_SW_POINTER = 20,
} mpv_render_param_type;

typedef struct {
    mpv_render_param_type type;
    void *data;
} mpv_render_param;

typedef void (*mpv_render_update_fn)(void *cb_ctx);

#define MPV_RENDER_UPDATE_FRAME (1ULL << 0)

static struct {
    void *dl;
    mpv_handle *(*create)(void);
    int (*initialize)(mpv_handle *);
    void (*terminate_destroy)(mpv_handle *);
    int (*set_option_string)(mpv_handle *, const char *, const char *);
    int (*set_property)(mpv_handle *, const char *, mpv_format, void *);
    int (*set_property_string)(mpv_handle *, const char *, const char *);
    int (*get_property)(mpv_handle *, const char *, mpv_format, void *);
    int (*command)(mpv_handle *, const char **);
    mpv_event *(*wait_event)(mpv_handle *, double);
    int (*render_context_create)(mpv_render_context **, mpv_handle *, mpv_render_param *);
    void (*render_context_set_update_callback)(mpv_render_context *, mpv_render_update_fn, void *);
    uint64_t (*render_context_update)(mpv_render_context *);
    int (*render_context_render)(mpv_render_context *, mpv_render_param *);
    void (*render_context_free)(mpv_render_context *);
} g_api;

static mpv_handle *g_mpv = NULL;
static mpv_render_context *g_rctx = NULL;
static atomic_int g_frame_dirty = 0;
static int g_last_w = 0;
static int g_last_h = 0;
static int g_has_frame = 0;
static int g_last_error = 0;
static int g_file_loaded = 0;
static int g_eof_event = 0;
static char g_pending_audio[4096];
static char g_pending_sub[4096];

typedef struct {
    double time_pos;
    double duration;
    double volume;
    int32_t paused;
    int32_t buffering;
    int32_t eof;
    int32_t muted;
    int32_t sub_visible;
    int32_t video_w;
    int32_t video_h;
    int32_t has_frame;
    int32_t mpv_ready;
    int32_t last_error;
    int32_t core_idle;
    int32_t file_loaded;
} MpvStatusC;

void ani_mac_set_cursor_hidden(int32_t hidden);

static void on_mpv_render_update(void *ctx) {
    (void)ctx;
    atomic_store_explicit(&g_frame_dirty, 1, memory_order_release);
}

static int load_libmpv(void) {
    if (g_api.dl) return 0;
    const char *env_path = getenv("ANIWATCH_LIBMPV");
    const char *candidates[] = {
        env_path,
        "/opt/homebrew/lib/libmpv.2.dylib",
        "/usr/local/lib/libmpv.2.dylib",
        "/Applications/IINA.app/Contents/Frameworks/libmpv.2.dylib",
        "libmpv.2.dylib",
        NULL,
    };
    void *dl = NULL;
    for (int i = 0; candidates[i] != NULL || i == 0; i++) {
        if (i == 0 && !candidates[0]) continue;
        if (!candidates[i]) break;
        dl = dlopen(candidates[i], RTLD_NOW | RTLD_LOCAL);
        if (dl) break;
    }
    if (!dl) return -1;

#define LOAD_SYM(field, name) do { \
    *(void **)(&g_api.field) = dlsym(dl, name); \
    if (!g_api.field) { dlclose(dl); return -2; } \
} while (0)

    LOAD_SYM(create, "mpv_create");
    LOAD_SYM(initialize, "mpv_initialize");
    LOAD_SYM(terminate_destroy, "mpv_terminate_destroy");
    LOAD_SYM(set_option_string, "mpv_set_option_string");
    LOAD_SYM(set_property, "mpv_set_property");
    LOAD_SYM(set_property_string, "mpv_set_property_string");
    LOAD_SYM(get_property, "mpv_get_property");
    LOAD_SYM(command, "mpv_command");
    LOAD_SYM(wait_event, "mpv_wait_event");
    LOAD_SYM(render_context_create, "mpv_render_context_create");
    LOAD_SYM(render_context_set_update_callback, "mpv_render_context_set_update_callback");
    LOAD_SYM(render_context_update, "mpv_render_context_update");
    LOAD_SYM(render_context_render, "mpv_render_context_render");
    LOAD_SYM(render_context_free, "mpv_render_context_free");
#undef LOAD_SYM

    g_api.dl = dl;
    return 0;
}

int32_t ani_mpv_init(void) {
    if (g_mpv && g_rctx) return 0;
    setlocale(LC_NUMERIC, "C");
    int rc = load_libmpv();
    if (rc != 0) return rc;

    g_mpv = g_api.create();
    if (!g_mpv) return -3;

    g_api.set_option_string(g_mpv, "vo", "libmpv");
    g_api.set_option_string(g_mpv, "hwdec", "auto-copy");
    g_api.set_option_string(g_mpv, "keep-open", "yes");
    g_api.set_option_string(g_mpv, "ytdl", "no");
    g_api.set_option_string(g_mpv, "audio-display", "no");
    g_api.set_option_string(g_mpv, "sub-auto", "no");
    g_api.set_option_string(g_mpv, "sub-font-size", "46");
    g_api.set_option_string(g_mpv, "network-timeout", "15");
    g_api.set_option_string(g_mpv, "cache", "yes");
    g_api.set_option_string(g_mpv, "demuxer-max-bytes", "64MiB");
    g_api.set_option_string(g_mpv, "demuxer-max-back-bytes", "32MiB");
    g_api.set_option_string(g_mpv, "user-agent",
        "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36");

    if (g_api.initialize(g_mpv) < 0) {
        g_api.terminate_destroy(g_mpv);
        g_mpv = NULL;
        return -4;
    }

    char sw_api[] = "sw";
    mpv_render_param params[] = {
        { MPV_RENDER_PARAM_API_TYPE, sw_api },
        { MPV_RENDER_PARAM_INVALID, NULL },
    };
    if (g_api.render_context_create(&g_rctx, g_mpv, params) < 0) {
        g_api.terminate_destroy(g_mpv);
        g_mpv = NULL;
        return -5;
    }
    g_api.render_context_set_update_callback(g_rctx, on_mpv_render_update, NULL);
    atomic_store(&g_frame_dirty, 0);
    g_has_frame = 0;
    g_last_error = 0;
    g_file_loaded = 0;
    g_eof_event = 0;
    return 0;
}

void ani_mpv_shutdown(void) {
    ani_mac_set_cursor_hidden(0);
    if (g_rctx) {
        g_api.render_context_set_update_callback(g_rctx, NULL, NULL);
        g_api.render_context_free(g_rctx);
        g_rctx = NULL;
    }
    if (g_mpv) {
        g_api.terminate_destroy(g_mpv);
        g_mpv = NULL;
    }
    g_has_frame = 0;
}

int32_t ani_mpv_load(
    const uint8_t *url_p, size_t url_n,
    const uint8_t *ref_p, size_t ref_n,
    const uint8_t *orig_p, size_t orig_n,
    const uint8_t *aud_p, size_t aud_n,
    const uint8_t *sub_p, size_t sub_n,
    int32_t is_hls,
    double start_sec
) {
    if (!g_mpv || !g_rctx) {
        int rc = ani_mpv_init();
        if (rc != 0) return rc;
    }
    char *url = dup_slice(url_p, url_n);
    char *ref = dup_slice(ref_p, ref_n);
    char *orig = dup_slice(orig_p, orig_n);
    char *aud = dup_slice(aud_p, aud_n);
    char *sub = dup_slice(sub_p, sub_n);
    if (!url || !ref || !orig || !aud || !sub) {
        free(url); free(ref); free(orig); free(aud); free(sub);
        return -10;
    }

    g_api.set_property_string(g_mpv, "referrer", ref);
    if (orig[0] != '\0') {
        size_t hlen = strlen(orig) + 16;
        char *hdr = (char *)malloc(hlen);
        if (hdr) {
            snprintf(hdr, hlen, "Origin: %s", orig);
            g_api.set_property_string(g_mpv, "http-header-fields", hdr);
            free(hdr);
        }
    } else {
        g_api.set_property_string(g_mpv, "http-header-fields", "");
    }

    if (is_hls && sub[0] == '\0') {
        g_api.set_property_string(g_mpv, "demuxer-lavf-format", "hls");
    } else {
        g_api.set_property_string(g_mpv, "demuxer-lavf-format", "");
    }

    snprintf(g_pending_audio, sizeof(g_pending_audio), "%s", aud);
    snprintf(g_pending_sub, sizeof(g_pending_sub), "%s", sub);
    g_last_error = 0;
    g_file_loaded = 0;
    g_eof_event = 0;

    if (start_sec >= 3.0) {
        char start_buf[64];
        snprintf(start_buf, sizeof(start_buf), "%.3f", start_sec);
        g_api.set_property_string(g_mpv, "start", start_buf);
    } else {
        g_api.set_property_string(g_mpv, "start", "none");
    }

    int pause_flag = 0;
    g_api.set_property(g_mpv, "pause", MPV_FORMAT_FLAG, &pause_flag);

    const char *cmd[] = { "loadfile", url, "replace", NULL };
    int rc = g_api.command(g_mpv, cmd);

    free(url); free(ref); free(orig); free(aud); free(sub);
    return rc;
}

void ani_mpv_stop(void) {
    if (!g_mpv) return;
    const char *cmd[] = { "stop", NULL };
    g_api.command(g_mpv, cmd);
    g_has_frame = 0;
    g_file_loaded = 0;
    g_pending_audio[0] = '\0';
    g_pending_sub[0] = '\0';
}

void ani_mpv_toggle_pause(void) {
    if (!g_mpv) return;
    const char *cmd[] = { "cycle", "pause", NULL };
    g_api.command(g_mpv, cmd);
}

void ani_mpv_set_pause(int32_t paused) {
    if (!g_mpv) return;
    int flag = paused ? 1 : 0;
    g_api.set_property(g_mpv, "pause", MPV_FORMAT_FLAG, &flag);
}

void ani_mpv_seek_abs(double seconds) {
    if (!g_mpv) return;
    if (seconds < 0.0) seconds = 0.0;
    char buf[64];
    snprintf(buf, sizeof(buf), "%.3f", seconds);
    const char *cmd[] = { "seek", buf, "absolute", NULL };
    g_api.command(g_mpv, cmd);
}

void ani_mpv_seek_rel(double delta) {
    if (!g_mpv) return;
    char buf[64];
    snprintf(buf, sizeof(buf), "%.3f", delta);
    const char *cmd[] = { "seek", buf, "relative", NULL };
    g_api.command(g_mpv, cmd);
}

void ani_mpv_set_volume(double vol) {
    if (!g_mpv) return;
    if (vol < 0.0) vol = 0.0;
    if (vol > 130.0) vol = 130.0;
    g_api.set_property(g_mpv, "volume", MPV_FORMAT_DOUBLE, &vol);
}

void ani_mpv_toggle_mute(void) {
    if (!g_mpv) return;
    const char *cmd[] = { "cycle", "mute", NULL };
    g_api.command(g_mpv, cmd);
}

void ani_mpv_toggle_sub(void) {
    if (!g_mpv) return;
    const char *cmd[] = { "cycle", "sub-visibility", NULL };
    g_api.command(g_mpv, cmd);
}

int32_t ani_mpv_render(uint8_t *out_p, size_t out_n, int32_t w, int32_t h) {
    if (!g_rctx || !out_p || w <= 0 || h <= 0) return 0;
    size_t need = (size_t)w * (size_t)h * 4;
    if (out_n < need) return 0;

    int dirty = atomic_exchange_explicit(&g_frame_dirty, 0, memory_order_acq_rel);
    int resized = (w != g_last_w || h != g_last_h);
    if (!dirty && !(resized && g_has_frame)) {
        return 0;
    }

    uint64_t flags = g_api.render_context_update(g_rctx);
    if (!((flags & MPV_RENDER_UPDATE_FRAME) || (resized && g_has_frame))) {
        return 0;
    }

    int size[2] = { w, h };
    char fmt[] = "bgra";
    size_t stride = (size_t)w * 4;
    mpv_render_param params[] = {
        { MPV_RENDER_PARAM_SW_SIZE, size },
        { MPV_RENDER_PARAM_SW_FORMAT, fmt },
        { MPV_RENDER_PARAM_SW_STRIDE, &stride },
        { MPV_RENDER_PARAM_SW_POINTER, out_p },
        { MPV_RENDER_PARAM_INVALID, NULL },
    };
    int rc = g_api.render_context_render(g_rctx, params);
    if (rc < 0) return 0;

    size_t px_count = (size_t)w * (size_t)h;
    uint32_t *px32 = (uint32_t *)out_p;
    for (size_t i = 0; i < px_count; i++) {
        px32[i] |= 0xFF000000u;
    }

    g_last_w = w;
    g_last_h = h;
    g_has_frame = 1;
    return 1;
}

void ani_mpv_poll_status(MpvStatusC *out_p, size_t out_n) {
    if (!out_p || out_n < 1) return;
    memset(out_p, 0, sizeof(MpvStatusC));
    out_p->volume = 100.0;
    out_p->sub_visible = 1;
    out_p->mpv_ready = (g_mpv && g_rctx) ? 1 : 0;
    out_p->has_frame = g_has_frame;
    out_p->last_error = g_last_error;
    out_p->file_loaded = g_file_loaded;
    if (!g_mpv) return;

    for (;;) {
        mpv_event *ev = g_api.wait_event(g_mpv, 0.0);
        if (!ev || ev->event_id == MPV_EVENT_NONE) break;
        if (ev->event_id == MPV_EVENT_FILE_LOADED) {
            g_file_loaded = 1;
            g_eof_event = 0;
            g_api.set_property_string(g_mpv, "start", "none");
            if (g_pending_audio[0] != '\0') {
                const char *acmd[] = { "audio-add", g_pending_audio, "select", NULL };
                g_api.command(g_mpv, acmd);
                g_pending_audio[0] = '\0';
            }
            if (g_pending_sub[0] != '\0') {
                const char *scmd[] = { "sub-add", g_pending_sub, "select", NULL };
                g_api.command(g_mpv, scmd);
                g_pending_sub[0] = '\0';
            }
        } else if (ev->event_id == MPV_EVENT_END_FILE) {
            mpv_event_end_file *ef = (mpv_event_end_file *)ev->data;
            if (ef) {
                if (ef->reason == 4 && ef->error < 0) {
                    g_last_error = ef->error;
                } else if (ef->reason == 0) {
                    g_eof_event = 1;
                }
            }
        }
    }

    double dval = 0.0;
    int flag = 0;
    int64_t ival = 0;

    if (g_api.get_property(g_mpv, "time-pos", MPV_FORMAT_DOUBLE, &dval) >= 0) out_p->time_pos = dval;
    if (g_api.get_property(g_mpv, "duration", MPV_FORMAT_DOUBLE, &dval) >= 0) out_p->duration = dval;
    if (g_api.get_property(g_mpv, "volume", MPV_FORMAT_DOUBLE, &dval) >= 0) out_p->volume = dval;
    if (g_api.get_property(g_mpv, "pause", MPV_FORMAT_FLAG, &flag) >= 0) out_p->paused = flag;
    if (g_api.get_property(g_mpv, "paused-for-cache", MPV_FORMAT_FLAG, &flag) >= 0) out_p->buffering = flag;
    if (g_api.get_property(g_mpv, "eof-reached", MPV_FORMAT_FLAG, &flag) >= 0) out_p->eof = flag || g_eof_event;
    if (g_api.get_property(g_mpv, "mute", MPV_FORMAT_FLAG, &flag) >= 0) out_p->muted = flag;
    if (g_api.get_property(g_mpv, "sub-visibility", MPV_FORMAT_FLAG, &flag) >= 0) out_p->sub_visible = flag;
    if (g_api.get_property(g_mpv, "core-idle", MPV_FORMAT_FLAG, &flag) >= 0) out_p->core_idle = flag;
    if (g_api.get_property(g_mpv, "dwidth", MPV_FORMAT_INT64, &ival) >= 0) out_p->video_w = (int32_t)ival;
    if (g_api.get_property(g_mpv, "dheight", MPV_FORMAT_INT64, &ival) >= 0) out_p->video_h = (int32_t)ival;

    out_p->has_frame = g_has_frame;
    out_p->last_error = g_last_error;
    out_p->file_loaded = g_file_loaded;
}

/* ---- Optional "Open in IINA" handoff ---- */

static const char *find_iina_cli(void) {
    static const char *paths[] = {
        "/Applications/IINA.app/Contents/MacOS/iina-cli",
        "/opt/homebrew/bin/iina",
        "/usr/local/bin/iina",
        NULL,
    };
    for (int i = 0; paths[i]; i++) {
        if (access(paths[i], X_OK) == 0) return paths[i];
    }
    return NULL;
}

static void *reap_child_thread(void *arg) {
    pid_t pid = (pid_t)(intptr_t)arg;
    int st = 0;
    (void)waitpid(pid, &st, 0);
    return NULL;
}

int32_t ani_player_has_iina(void) {
    return find_iina_cli() ? 1 : 0;
}

int32_t ani_player_open_iina(
    const uint8_t *url_p, size_t url_n,
    const uint8_t *ref_p, size_t ref_n,
    const uint8_t *orig_p, size_t orig_n,
    const uint8_t *aud_p, size_t aud_n,
    const uint8_t *sub_p, size_t sub_n,
    const uint8_t *title_p, size_t title_n,
    int32_t is_hls,
    double start_sec
) {
    const char *iina = find_iina_cli();
    if (!iina) return -1;

    char *url = dup_slice(url_p, url_n);
    char *ref = dup_slice(ref_p, ref_n);
    char *orig = dup_slice(orig_p, orig_n);
    char *aud = dup_slice(aud_p, aud_n);
    char *sub = dup_slice(sub_p, sub_n);
    char *title = dup_slice(title_p, title_n);
    if (!url || !ref || !orig || !aud || !sub || !title) {
        free(url); free(ref); free(orig); free(aud); free(sub); free(title);
        return -2;
    }

    char *args_alloc[12];
    int n_alloc = 0;
    const char *argv[20];
    int argc = 0;
    char start_arg[96];

    argv[argc++] = iina;
    argv[argc++] = "--no-stdin";
    argv[argc++] = "--mpv-resume-playback=no";

    if (ref[0] != '\0') {
        size_t sz = strlen(ref) + 24;
        char *a = (char *)malloc(sz);
        snprintf(a, sz, "--mpv-referrer=%s", ref);
        args_alloc[n_alloc++] = a;
        argv[argc++] = a;
    }
    if (orig[0] != '\0') {
        size_t sz = strlen(orig) + 40;
        char *a = (char *)malloc(sz);
        snprintf(a, sz, "--mpv-http-header-fields=Origin: %s", orig);
        args_alloc[n_alloc++] = a;
        argv[argc++] = a;
    }
    if (is_hls && sub[0] == '\0') {
        argv[argc++] = "--mpv-demuxer-lavf-format=hls";
    }
    if (aud[0] != '\0') {
        char *esc = escape_colons(aud);
        if (esc) {
            size_t sz = strlen(esc) + 24;
            char *a = (char *)malloc(sz);
            snprintf(a, sz, "--mpv-audio-files=%s", esc);
            free(esc);
            args_alloc[n_alloc++] = a;
            argv[argc++] = a;
        }
    }
    if (sub[0] != '\0') {
        char *esc = escape_colons(sub);
        if (esc) {
            size_t sz = strlen(esc) + 24;
            char *a = (char *)malloc(sz);
            snprintf(a, sz, "--mpv-sub-files=%s", esc);
            free(esc);
            args_alloc[n_alloc++] = a;
            argv[argc++] = a;
        }
    }
    if (title[0] != '\0') {
        size_t sz = strlen(title) + 32;
        char *a = (char *)malloc(sz);
        snprintf(a, sz, "--mpv-force-media-title=%s", title);
        args_alloc[n_alloc++] = a;
        argv[argc++] = a;
    }
    if (start_sec >= 3.0) {
        snprintf(start_arg, sizeof(start_arg), "--mpv-start=%.3f", start_sec);
        argv[argc++] = start_arg;
    }
    argv[argc++] = url;
    argv[argc++] = NULL;

    posix_spawn_file_actions_t fa;
    posix_spawn_file_actions_init(&fa);
    int devnull = open("/dev/null", O_RDWR);
    if (devnull >= 0) {
        posix_spawn_file_actions_adddup2(&fa, devnull, STDIN_FILENO);
        posix_spawn_file_actions_adddup2(&fa, devnull, STDOUT_FILENO);
        posix_spawn_file_actions_adddup2(&fa, devnull, STDERR_FILENO);
        posix_spawn_file_actions_addclose(&fa, devnull);
    }
    pid_t pid = 0;
    int rc = posix_spawn(&pid, iina, &fa, NULL, (char *const *)argv, environ);
    posix_spawn_file_actions_destroy(&fa);
    if (devnull >= 0) close(devnull);
    if (rc == 0 && pid > 0) {
        pthread_t th;
        if (pthread_create(&th, NULL, reap_child_thread, (void *)(intptr_t)pid) == 0) {
            pthread_detach(th);
        }
    }

    for (int i = 0; i < n_alloc; i++) free(args_alloc[i]);
    free(url); free(ref); free(orig); free(aud); free(sub); free(title);
    return rc == 0 ? 0 : -3;
}

/* ---- macOS fullscreen state & cursor auto-hide helpers ---- */

static int g_cursor_hidden = 0;

int32_t ani_mac_is_fullscreen(void) {
#ifdef __APPLE__
    Class nsAppCls = objc_getClass("NSApplication");
    if (!nsAppCls) return 0;
    id app = ((id (*)(id, SEL))objc_msgSend)((id)nsAppCls, sel_registerName("sharedApplication"));
    if (!app) return 0;
    id wins = ((id (*)(id, SEL))objc_msgSend)(app, sel_registerName("windows"));
    if (!wins) return 0;
    unsigned long count = ((unsigned long (*)(id, SEL))objc_msgSend)(wins, sel_registerName("count"));
    SEL objAtIdx = sel_registerName("objectAtIndex:");
    SEL styleMaskSel = sel_registerName("styleMask");
    for (unsigned long i = 0; i < count; i++) {
        id w = ((id (*)(id, SEL, unsigned long))objc_msgSend)(wins, objAtIdx, i);
        if (!w) continue;
        unsigned long mask = ((unsigned long (*)(id, SEL))objc_msgSend)(w, styleMaskSel);
        if (mask & (1UL << 14)) return 1;
    }
#endif
    return 0;
}

void ani_mac_set_cursor_hidden(int32_t hidden) {
#ifdef __APPLE__
    if (hidden && !g_cursor_hidden) {
        CGDisplayHideCursor(CGMainDisplayID());
        g_cursor_hidden = 1;
    } else if (!hidden && g_cursor_hidden) {
        CGDisplayShowCursor(CGMainDisplayID());
        g_cursor_hidden = 0;
    }
#else
    (void)hidden;
#endif
}

/* ---- Non-blocking background HTTP fetcher (uses curl-impersonate like ani-cli) ---- */

#define MAX_FETCH_SLOTS 16
#define MAX_FETCH_BYTES (16 * 1024 * 1024)

typedef struct {
    int state;
    uint64_t job_id;
    int32_t http_code;
    char *url;
    char *referer;
    char *origin;
    uint8_t *body;
    size_t body_len;
} FetchSlot;

static pthread_mutex_t g_fetch_mu = PTHREAD_MUTEX_INITIALIZER;
static FetchSlot g_fetch_slots[MAX_FETCH_SLOTS];

static const char *find_curl_exe(void) {
    static const char *paths[] = {
        "/opt/homebrew/bin/curl_firefox135",
        "/opt/homebrew/bin/curl_chrome136",
        "/opt/homebrew/bin/curl_chrome116",
        "/usr/local/bin/curl_firefox135",
        "/usr/local/bin/curl_chrome136",
        "/opt/homebrew/opt/curl/bin/curl",
        "/usr/bin/curl",
        NULL,
    };
    for (int i = 0; paths[i]; i++) {
        if (access(paths[i], X_OK) == 0) return paths[i];
    }
    return "/usr/bin/curl";
}

static void *fetch_worker(void *arg) {
    int idx = (int)(intptr_t)arg;
    pthread_mutex_lock(&g_fetch_mu);
    char *url = g_fetch_slots[idx].url;
    char *ref = g_fetch_slots[idx].referer;
    char *orig = g_fetch_slots[idx].origin;
    pthread_mutex_unlock(&g_fetch_mu);

    const char *curl_bin = find_curl_exe();
    char ref_hdr[2048];
    char orig_hdr[2048];
    const char *argv[24];
    int argc = 0;
    argv[argc++] = curl_bin;
    argv[argc++] = "-sL";
    argv[argc++] = "--max-time";
    argv[argc++] = "15";
    argv[argc++] = "-A";
    argv[argc++] = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36";
    if (ref && ref[0] != '\0') {
        snprintf(ref_hdr, sizeof(ref_hdr), "Referer: %s", ref);
        argv[argc++] = "-H";
        argv[argc++] = ref_hdr;
    }
    if (orig && orig[0] != '\0') {
        snprintf(orig_hdr, sizeof(orig_hdr), "Origin: %s", orig);
        argv[argc++] = "-H";
        argv[argc++] = orig_hdr;
    }
    argv[argc++] = "-w";
    argv[argc++] = "\n%{http_code}";
    argv[argc++] = url;
    argv[argc++] = NULL;

    int pipefd[2];
    uint8_t *buf = NULL;
    size_t len = 0;
    size_t cap = 0;
    int32_t http_code = -1;

    if (pipe(pipefd) == 0) {
        posix_spawn_file_actions_t fa;
        posix_spawn_file_actions_init(&fa);
        posix_spawn_file_actions_addclose(&fa, pipefd[0]);
        posix_spawn_file_actions_adddup2(&fa, pipefd[1], STDOUT_FILENO);
        posix_spawn_file_actions_addclose(&fa, pipefd[1]);
        int devnull = open("/dev/null", O_WRONLY);
        if (devnull >= 0) {
            posix_spawn_file_actions_adddup2(&fa, devnull, STDERR_FILENO);
            posix_spawn_file_actions_addclose(&fa, devnull);
        }

        pid_t pid = 0;
        int spawn_rc = posix_spawn(&pid, curl_bin, &fa, NULL, (char *const *)argv, environ);
        posix_spawn_file_actions_destroy(&fa);
        close(pipefd[1]);
        if (devnull >= 0) close(devnull);

        if (spawn_rc == 0) {
            uint8_t tmp[16384];
            for (;;) {
                ssize_t n = read(pipefd[0], tmp, sizeof(tmp));
                if (n < 0) {
                    if (errno == EINTR) continue;
                    break;
                }
                if (n == 0) break;
                if (len + (size_t)n > MAX_FETCH_BYTES) {
                    n = (ssize_t)(MAX_FETCH_BYTES - len);
                }
                if (n > 0) {
                    if (len + (size_t)n > cap) {
                        size_t ncap = cap ? cap * 2 : 32768;
                        while (ncap < len + (size_t)n) ncap *= 2;
                        uint8_t *nb = (uint8_t *)realloc(buf, ncap);
                        if (!nb) break;
                        buf = nb;
                        cap = ncap;
                    }
                    memcpy(buf + len, tmp, (size_t)n);
                    len += (size_t)n;
                }
            }
            close(pipefd[0]);
            int st = 0;
            waitpid(pid, &st, 0);

            if (buf && len >= 4) {
                size_t nl = len;
                while (nl > 0 && buf[nl - 1] != '\n') nl--;
                if (nl > 0 && buf[nl - 1] == '\n') {
                    char code_s[16];
                    size_t clen = len - nl;
                    if (clen > 0 && clen < sizeof(code_s)) {
                        memcpy(code_s, buf + nl, clen);
                        code_s[clen] = '\0';
                        http_code = atoi(code_s);
                        len = nl - 1;
                    }
                }
            }
            if (http_code == 0) http_code = -2;
        } else {
            close(pipefd[0]);
            http_code = -3;
        }
    }

    pthread_mutex_lock(&g_fetch_mu);
    free(g_fetch_slots[idx].url);
    free(g_fetch_slots[idx].referer);
    free(g_fetch_slots[idx].origin);
    g_fetch_slots[idx].url = NULL;
    g_fetch_slots[idx].referer = NULL;
    g_fetch_slots[idx].origin = NULL;
    g_fetch_slots[idx].body = buf;
    g_fetch_slots[idx].body_len = len;
    g_fetch_slots[idx].http_code = http_code;
    g_fetch_slots[idx].state = 2;
    pthread_mutex_unlock(&g_fetch_mu);
    return NULL;
}

int32_t ani_fetch_start(
    uint64_t job_id,
    const uint8_t *url_p, size_t url_n,
    const uint8_t *ref_p, size_t ref_n,
    const uint8_t *orig_p, size_t orig_n
) {
    char *url = dup_slice(url_p, url_n);
    char *ref = dup_slice(ref_p, ref_n);
    char *orig = dup_slice(orig_p, orig_n);
    if (!url || !ref || !orig) {
        free(url); free(ref); free(orig);
        return -1;
    }

    pthread_mutex_lock(&g_fetch_mu);
    int slot = -1;
    for (int i = 0; i < MAX_FETCH_SLOTS; i++) {
        if (g_fetch_slots[i].state == 0) {
            slot = i;
            g_fetch_slots[i].state = 1;
            g_fetch_slots[i].job_id = job_id;
            g_fetch_slots[i].http_code = 0;
            g_fetch_slots[i].url = url;
            g_fetch_slots[i].referer = ref;
            g_fetch_slots[i].origin = orig;
            g_fetch_slots[i].body = NULL;
            g_fetch_slots[i].body_len = 0;
            break;
        }
    }
    pthread_mutex_unlock(&g_fetch_mu);

    if (slot < 0) {
        free(url); free(ref); free(orig);
        return -2;
    }

    pthread_t th;
    if (pthread_create(&th, NULL, fetch_worker, (void *)(intptr_t)slot) != 0) {
        pthread_mutex_lock(&g_fetch_mu);
        free(g_fetch_slots[slot].url);
        free(g_fetch_slots[slot].referer);
        free(g_fetch_slots[slot].origin);
        memset(&g_fetch_slots[slot], 0, sizeof(FetchSlot));
        pthread_mutex_unlock(&g_fetch_mu);
        return -3;
    }
    pthread_detach(th);
    return 0;
}

typedef struct {
    uint64_t job_id;
    uint64_t body_len;
    int32_t http_code;
    int32_t slot_idx;
} FetchMetaC;

int32_t ani_fetch_poll(FetchMetaC *out_p, size_t out_n) {
    if (!out_p || out_n < 1) return 0;
    pthread_mutex_lock(&g_fetch_mu);
    for (int i = 0; i < MAX_FETCH_SLOTS; i++) {
        if (g_fetch_slots[i].state == 2) {
            out_p->job_id = g_fetch_slots[i].job_id;
            out_p->body_len = (uint64_t)g_fetch_slots[i].body_len;
            out_p->http_code = g_fetch_slots[i].http_code;
            out_p->slot_idx = i;
            pthread_mutex_unlock(&g_fetch_mu);
            return 1;
        }
    }
    pthread_mutex_unlock(&g_fetch_mu);
    return 0;
}

int32_t ani_fetch_take(int32_t slot_idx, uint8_t *out_p, size_t out_n) {
    if (slot_idx < 0 || slot_idx >= MAX_FETCH_SLOTS) return -1;
    pthread_mutex_lock(&g_fetch_mu);
    if (g_fetch_slots[slot_idx].state != 2) {
        pthread_mutex_unlock(&g_fetch_mu);
        return -2;
    }
    size_t n = g_fetch_slots[slot_idx].body_len;
    if (n > 0 && out_p && out_n >= n && g_fetch_slots[slot_idx].body) {
        memcpy(out_p, g_fetch_slots[slot_idx].body, n);
    }
    free(g_fetch_slots[slot_idx].body);
    memset(&g_fetch_slots[slot_idx], 0, sizeof(FetchSlot));
    pthread_mutex_unlock(&g_fetch_mu);
    return 0;
}
