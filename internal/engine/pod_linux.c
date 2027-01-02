#include <glib/gstdio.h>
#include <gtk/gtk.h>
#include <stdbool.h>
#include <stdio.h>
#include <string.h>
#include <webkit/webkit.h>
#include "_cgo_export.h"

#define APP_ID "io.github.danielradosa.dolphin"
#define SCRIPT_WORLD "dolphin"
#define PORTAL_NAME "org.freedesktop.portal.Desktop"
#define PORTAL_PATH "/org/freedesktop/portal/desktop"
#define PORTAL_SETTINGS "org.freedesktop.portal.Settings"
#define PORTAL_LOOK "org.freedesktop.appearance"
#define PREFERS_DARK "gtk-application-prefer-dark-theme"

enum {
	normalFontSize = 12,
	maxUpgrades = 5,
	firstErrorStatus = 400,
	webKitContentBlocked = 104,
	firstDigitKey = 10,
	portalTimeout = 500,
	portalPrefersDark = 1,
	wipeTimeout = 2000,
	refusedDownload = -1,
};

enum { heldCommand = 1, heldControl = 2, heldAlt = 4, heldShift = 8, allHeld = 15 };

typedef struct {
	int held;
	guint key;
	char *action;
} Shortcut;

static struct {
	char *theme, *font;
	char **colors;
	int size;
	GArray *shortcuts;
} look;

#define tabStripHeight scaled(28)
#define maxTabWidth scaled(220)
#define plusWidth scaled(30)

typedef struct {
	int id;
	WebKitWebView *web;
	char *pageURL;
	gboolean showingError;
	guint status;
	guint shownStatus;
	int upgrades;
} Tab;

typedef struct {
	int tab;
	char *event;
	char *url;
} Task;

typedef void (*FiltersDone)(gboolean ok);

static struct {
	GMainLoop *loop;
	GtkWidget *window, *strip, *plus, *pages, *line, *modeLabel, *sideLabel, *zoomPercent, *address, *entry, *message, *suggestions;
	GPtrArray *rows;
	int picked;
	GtkCssProvider *css;
	WebKitNetworkSession *session;
	WebKitSettings *settings;
	GHashTable *tabs;
	GPtrArray *tabItems;
	Tab *active, *fullscreen;
	int lastTab;
	char *mode, *keyScript, *pageScript, *dataDir;
	gboolean systemDark;
	WebKitUserContentFilterStore *filterStore;
	char *filterID;
	GPtrArray *filters, *newFilters;
	GHashTable *downloads;
	int pendingFilters;
	gboolean compilingFilters, filterFailed;
	FiltersDone filtersDone;
	gboolean ready, closing, editing, typing, submitting, settingText, saveHistory;
} pod;

static void showProblem(Tab *tab, char *kind, const char *detail, const char *url, gboolean needsHTTP);
static void upgrade(Tab *tab, const char *url);

static char *chars(const char *s) {
	return (char *)(s ? s : "");
}

static Tab *tabWithID(int id) {
	return g_hash_table_lookup(pod.tabs, GINT_TO_POINTER(id));
}

static gboolean runTask(gpointer data) {
	Task *task = data;
	if (pod.closing) {
		return G_SOURCE_REMOVE;
	}
	if (task->url) {
		Tab *tab = tabWithID(task->tab);
		if (tab) {
			webkit_web_view_load_uri(tab->web, task->url);
		}
	} else {
		podTabEvent(task->event, task->tab);
	}
	return G_SOURCE_REMOVE;
}

static void freeTask(gpointer data) {
	Task *task = data;
	g_free(task->event);
	g_free(task->url);
	g_free(task);
}

static void later(int tab, const char *event, const char *url) {
	Task *task = g_new0(Task, 1);
	task->tab = tab;
	task->event = g_strdup(event);
	task->url = g_strdup(url);
	g_idle_add_full(G_PRIORITY_DEFAULT, runTask, task, freeTask);
}

static int scaled(int length) {
	return (length * look.size + normalFontSize / 2) / normalFontSize;
}

static void useColors(void) {
	gboolean dark = FALSE;
	g_object_get(gtk_settings_get_default(), PREFERS_DARK, &dark, NULL);
	const char *bar = look.colors[dark ? 1 : 0], *page = look.colors[dark ? 3 : 2];
	const char *ink = look.colors[dark ? 5 : 4], *quiet = look.colors[dark ? 7 : 6], *error = look.colors[dark ? 9 : 8];
	char *font = *look.font ? g_strdup_printf("window.dolphin { font-family: \"%s\"; }", look.font) : g_strdup("");
	char *css = g_strdup_printf(
		"%6$s"
		"window.dolphin, window.dolphin headerbar, .dolphin-bar { background: %1$s; color: %3$s; box-shadow: none; }"
		"window.dolphin headerbar { border: none; }"
		".dolphin-pages { background: %2$s; }"
		".dolphin-tab { background: %1$s; }"
		".dolphin-tab.active { background: %2$s; }"
		".dolphin-bar button { background: none; border: none; box-shadow: none; outline: none; border-radius: 0;"
		" min-width: 0; min-height: 0; padding: 0; font-size: %7$dpx; font-weight: normal; color: %4$s; }"
		".dolphin-bar button.title { padding: 0 0 0 10px; }"
		".dolphin-bar button image { -gtk-icon-size: %7$dpx; }"
		".dolphin-tab.active button.title { color: %3$s; }"
		".dolphin-line { min-height: %9$dpx; font-size: %7$dpx; }"
		".dolphin-mode { min-width: %10$dpx; padding-left: 10px; font-weight: 500; color: %3$s; }"
		".dolphin-side { min-width: %11$dpx; padding-right: 10px; color: %4$s; }"
		".dolphin-line button { min-width: %12$dpx; }"
		".dolphin-line button.percent { min-width: %13$dpx; font-feature-settings: \"tnum\"; }"
		".dolphin-suggestions button { padding: 0 10px; min-height: %9$dpx; }"
		".dolphin-suggestions.indented button { padding-left: %14$dpx; }"
		".dolphin-suggestions button.picked { background: %2$s; color: %3$s; }"
		".dolphin-suggestions .name { font-size: %8$dpx; color: %3$s; }"
		".dolphin-address.editing { background: %2$s; }"
		".dolphin-address entry { background: none; border: none; box-shadow: none; outline: none; border-radius: 0;"
		" min-height: 0; padding: 0 6px; font-size: %8$dpx; color: %3$s; }"
		".dolphin-message { padding: 0 6px; font-size: %8$dpx; color: %3$s; }"
		".dolphin-message.error { color: %5$s; }"
		".dolphin-address.alone entry, .dolphin-address.alone .dolphin-message { padding-left: 10px; }",
		bar, page, ink, quiet, error, font, look.size, scaled(13), scaled(26), scaled(54), scaled(66), scaled(24), scaled(42), scaled(54) + 16);
	g_free(font);
	gtk_css_provider_load_from_string(pod.css, css);
	g_free(css);
}

static void useSystemScheme(GVariant *value) {
	g_variant_ref(value);
	while (g_variant_is_of_type(value, G_VARIANT_TYPE_VARIANT)) {
		GVariant *inner = g_variant_get_variant(value);
		g_variant_unref(value);
		value = inner;
	}
	if (g_variant_is_of_type(value, G_VARIANT_TYPE_UINT32)) {
		gboolean dark = g_variant_get_uint32(value) == portalPrefersDark;
		g_object_set(gtk_settings_get_default(), PREFERS_DARK, dark, NULL);
	}
	g_variant_unref(value);
}

static void systemSettingChanged(GDBusConnection *bus, const char *sender, const char *path, const char *interface,
                                 const char *signal, GVariant *parameters, gpointer data) {
	if (!g_variant_is_of_type(parameters, G_VARIANT_TYPE("(ssv)"))) {
		return;
	}
	const char *group, *key;
	GVariant *value;
	g_variant_get(parameters, "(&s&sv)", &group, &key, &value);
	if (g_str_equal(key, "color-scheme") && g_str_equal(look.theme, "system")) {
		useSystemScheme(value);
	}
	g_variant_unref(value);
}

static void followSystemScheme(void) {
	GDBusConnection *bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, NULL);
	if (!bus) {
		return;
	}
	static guint subscription;
	if (!subscription) {
		subscription = g_dbus_connection_signal_subscribe(bus, PORTAL_NAME, PORTAL_SETTINGS, "SettingChanged", PORTAL_PATH,
		                                                  PORTAL_LOOK, G_DBUS_SIGNAL_FLAGS_NONE, systemSettingChanged, NULL, NULL);
	}
	GVariant *reply = g_dbus_connection_call_sync(bus, PORTAL_NAME, PORTAL_PATH, PORTAL_SETTINGS, "Read",
	                                              g_variant_new("(ss)", PORTAL_LOOK, "color-scheme"),
	                                              G_VARIANT_TYPE("(v)"), G_DBUS_CALL_FLAGS_NONE, portalTimeout, NULL, NULL);
	if (reply) {
		GVariant *value = g_variant_get_child_value(reply, 0);
		useSystemScheme(value);
		g_variant_unref(value);
		g_variant_unref(reply);
	}
}

static void useTheme(void) {
	gboolean follows = g_str_equal(look.theme, "system");
	g_object_set(gtk_settings_get_default(), PREFERS_DARK, follows ? pod.systemDark : g_str_equal(look.theme, "dark"), NULL);
	if (follows) {
		followSystemScheme();
	}
}

static void setClass(GtkWidget *widget, const char *name, gboolean on) {
	if (on) {
		gtk_widget_add_css_class(widget, name);
	} else {
		gtk_widget_remove_css_class(widget, name);
	}
}

static void clearSuggestions(void) {
	while (pod.rows->len > 0) {
		gtk_box_remove(GTK_BOX(pod.suggestions), g_ptr_array_steal_index(pod.rows, pod.rows->len - 1));
	}
	pod.picked = -1;
	gtk_widget_set_visible(pod.suggestions, FALSE);
}

static void updateLine(void) {
	if (!pod.editing) {
		clearSuggestions();
	}
	gboolean showsMessage = !pod.editing && *gtk_label_get_text(GTK_LABEL(pod.message));
	gtk_stack_set_visible_child(GTK_STACK(pod.address), showsMessage ? pod.message : pod.entry);
	setClass(pod.address, "editing", pod.editing);
	setClass(pod.address, "alone", !*pod.mode);
	gtk_widget_set_visible(pod.modeLabel, *pod.mode);
	gtk_label_set_text(GTK_LABEL(pod.modeLabel), pod.editing ? "Address" : pod.mode);
}

static void clearMessage(void) {
	if (*gtk_label_get_text(GTK_LABEL(pod.message))) {
		gtk_label_set_text(GTK_LABEL(pod.message), "");
		updateLine();
	}
}

static void setAddress(const char *text) {
	pod.settingText = TRUE;
	gtk_editable_set_text(GTK_EDITABLE(pod.entry), text);
	pod.settingText = FALSE;
}

static void focusPage(void) {
	if (pod.active) {
		gtk_widget_grab_focus(GTK_WIDGET(pod.active->web));
	}
}

static void focusAddress(void) {
	gtk_stack_set_visible_child(GTK_STACK(pod.address), pod.entry);
	gtk_widget_grab_focus(pod.entry);
}

static void showPageURL(Tab *tab) {
	podURLChange(tab->id, chars(tab->pageURL));
}

static void runAction(const char *name) {
	if (pod.ready) {
		podTabEvent(chars(name), 0);
	}
}

static gboolean selectAddress(gpointer data) {
	if (pod.editing && !pod.typing) {
		gtk_editable_select_region(GTK_EDITABLE(pod.entry), 0, -1);
	}
	return G_SOURCE_REMOVE;
}

static void addressFocused(GtkEventControllerFocus *focus, gpointer data) {
	if (pod.editing) {
		return;
	}
	pod.editing = TRUE;
	gtk_label_set_text(GTK_LABEL(pod.message), "");
	updateLine();
	g_idle_add(selectAddress, NULL);
}

static void addressLeft(GtkEventControllerFocus *focus, gpointer data) {
	if (!gtk_window_is_active(GTK_WINDOW(pod.window))) {
		return;
	}
	pod.editing = FALSE;
	pod.typing = FALSE;
	updateLine();
	if (!pod.submitting && pod.active) {
		showPageURL(pod.active);
	}
}

static void addressChanged(GtkEditable *entry, gpointer data) {
	if (!pod.settingText) {
		pod.typing = TRUE;
		podTyping(chars(gtk_editable_get_text(entry)));
	}
}

static const char *addressOf(GtkWidget *row) {
	return g_object_get_data(G_OBJECT(row), "address");
}

static void submitText(const char *text) {
	if (!pod.ready) {
		return;
	}
	char *input = g_strdup(text);
	pod.typing = FALSE;
	pod.submitting = TRUE;
	podSubmitURL(input);
	focusPage();
	pod.submitting = FALSE;
	g_free(input);
}

static void addressSubmitted(GtkEntry *entry, gpointer data) {
	gboolean hasPick = pod.picked >= 0 && pod.picked < (int)pod.rows->len;
	submitText(hasPick ? addressOf(g_ptr_array_index(pod.rows, pod.picked)) : gtk_editable_get_text(GTK_EDITABLE(entry)));
}

static void suggestionClicked(GtkButton *row, gpointer data) {
	submitText(addressOf(GTK_WIDGET(row)));
}

static gboolean pickSuggestion(int step) {
	int count = (int)pod.rows->len;
	if (count == 0) {
		return FALSE;
	}
	pod.picked = (pod.picked + 1 + step + count + 1) % (count + 1) - 1;
	for (int i = 0; i < count; i++) {
		setClass(g_ptr_array_index(pod.rows, i), "picked", i == pod.picked);
	}
	return TRUE;
}

static gboolean pickWith(guint key) {
	switch (key) {
		case GDK_KEY_Up:
		case GDK_KEY_KP_Up:
		case GDK_KEY_Tab:
			return pickSuggestion(1);
		case GDK_KEY_Down:
		case GDK_KEY_KP_Down:
		case GDK_KEY_ISO_Left_Tab:
			return pickSuggestion(-1);
		default:
			return FALSE;
	}
}

static int digitOf(guint keycode) {
	static const guint numberPad[] = {87, 88, 89, 83, 84, 85, 79, 80, 81};
	for (int i = 0; i < 9; i++) {
		if (keycode == (guint)(firstDigitKey + i) || keycode == numberPad[i]) {
			return i + 1;
		}
	}
	return 0;
}

static guint plainKey(guint key) {
	switch (key) {
		case GDK_KEY_ISO_Left_Tab:
			return GDK_KEY_Tab;
		case GDK_KEY_KP_Add:
			return GDK_KEY_plus;
		case GDK_KEY_KP_Subtract:
			return GDK_KEY_minus;
		case GDK_KEY_KP_Enter:
			return GDK_KEY_Return;
		default:
			return gdk_keyval_to_lower(key);
	}
}

static gboolean changesWithShift(guint key) {
	gunichar letter = gdk_keyval_to_unicode(key);
	return !g_unichar_isgraph(letter) || g_unichar_isalpha(letter);
}

static const char *actionFor(guint pressed, guint keycode, GdkModifierType modifiers) {
	static char tabAction[] = "tab_0";
	guint key = plainKey(pressed);
	int held = (modifiers & GDK_CONTROL_MASK ? heldControl : 0) | (modifiers & GDK_ALT_MASK ? heldAlt : 0) |
		(modifiers & GDK_SHIFT_MASK ? heldShift : 0) | (modifiers & GDK_SUPER_MASK ? heldCommand : 0);
	int compared = changesWithShift(key) ? held : held & ~heldShift;
	for (guint i = 0; i < look.shortcuts->len; i++) {
		Shortcut *shortcut = &g_array_index(look.shortcuts, Shortcut, i);
		if (shortcut->key == key && (shortcut->held == held || shortcut->held == compared)) {
			return shortcut->action;
		}
	}
	int digit = digitOf(keycode);
	if (digit > 0 && held == heldControl) {
		tabAction[4] = (char)('0' + digit);
		return tabAction;
	}
	return NULL;
}

static gboolean keyPressed(GtkEventControllerKey *keys, guint key, guint keycode, GdkModifierType held, gpointer data) {
	clearMessage();
	const char *action = actionFor(key, keycode, held);
	if (action) {
		runAction(action);
		return TRUE;
	}
	if (pod.editing && !(held & (GDK_CONTROL_MASK | GDK_ALT_MASK)) && pickWith(key)) {
		return TRUE;
	}
	if (key == GDK_KEY_Escape && pod.editing) {
		focusPage();
		return TRUE;
	}
	return FALSE;
}

static void mousePressed(GtkGestureClick *click, int presses, double x, double y, gpointer data) {
	clearMessage();
}

static int tabOf(GtkWidget *button) {
	return GPOINTER_TO_INT(g_object_get_data(G_OBJECT(gtk_widget_get_parent(button)), "tab"));
}

static void tabPicked(GtkButton *button, gpointer data) {
	later(tabOf(GTK_WIDGET(button)), "picked", NULL);
}

static void tabClosed(GtkButton *button, gpointer data) {
	later(tabOf(GTK_WIDGET(button)), "closed", NULL);
}

static void plusClicked(GtkButton *button, gpointer data) {
	runAction("new_tab");
}

static GtkWidget *iconButton(const char *icon, const char *name, GCallback clicked) {
	GtkWidget *button = gtk_button_new_from_icon_name(icon);
	gtk_widget_set_tooltip_text(button, name);
	gtk_widget_set_focusable(button, FALSE);
	gtk_accessible_update_property(GTK_ACCESSIBLE(button), GTK_ACCESSIBLE_PROPERTY_LABEL, name, -1);
	g_signal_connect(button, "clicked", clicked, NULL);
	return button;
}

static void addTabItem(void) {
	GtkWidget *item = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_widget_add_css_class(item, "dolphin-tab");

	GtkWidget *words = gtk_label_new("");
	gtk_label_set_ellipsize(GTK_LABEL(words), PANGO_ELLIPSIZE_END);
	gtk_label_set_xalign(GTK_LABEL(words), 0);
	GtkWidget *title = gtk_button_new();
	gtk_button_set_child(GTK_BUTTON(title), words);
	gtk_widget_add_css_class(title, "title");
	gtk_widget_set_focusable(title, FALSE);
	gtk_widget_set_hexpand(title, TRUE);
	g_signal_connect(title, "clicked", G_CALLBACK(tabPicked), NULL);
	gtk_box_append(GTK_BOX(item), title);

	GtkWidget *close = iconButton("window-close-symbolic", "Close tab", G_CALLBACK(tabClosed));
	gtk_widget_set_size_request(close, scaled(24), -1);
	gtk_box_append(GTK_BOX(item), close);

	g_object_set_data(G_OBJECT(item), "title", title);
	gtk_widget_insert_before(item, pod.strip, pod.plus);
	g_ptr_array_add(pod.tabItems, item);
}

static void measureStrip(GtkWidget *strip, GtkOrientation orientation, int size, int *minimum, int *natural,
                         int *minimumBaseline, int *naturalBaseline) {
	*minimum = *natural = orientation == GTK_ORIENTATION_VERTICAL ? tabStripHeight : 0;
}

static void placeInStrip(GtkWidget *widget, int x, int width, int height) {
	int least;
	gtk_widget_measure(widget, GTK_ORIENTATION_HORIZONTAL, -1, &least, NULL, NULL, NULL);
	gtk_widget_measure(widget, GTK_ORIENTATION_VERTICAL, MAX(width, least), NULL, NULL, NULL, NULL);
	GtkAllocation place = {x, 0, MAX(width, least), height};
	gtk_widget_size_allocate(widget, &place, -1);
}

static void layoutStrip(GtkWidget *strip, int width, int height, int baseline) {
	int count = (int)pod.tabItems->len;
	int tabWidth = count > 0 ? MIN(maxTabWidth, (width - plusWidth) / count) : 0;
	for (int i = 0; i < count; i++) {
		placeInStrip(g_ptr_array_index(pod.tabItems, i), i * tabWidth, tabWidth, height);
	}
	placeInStrip(pod.plus, count * tabWidth, plusWidth, height);
}

static gboolean windowClosed(GtkWindow *window, gpointer data) {
	pod.ready = FALSE;
	pod.closing = TRUE;
	int width, height;
	gtk_window_get_default_size(window, &width, &height);
	char *state = g_strdup_printf("%d %d %d", width, height, gtk_window_is_maximized(window));
	podQuit(state);
	g_free(state);
	gtk_widget_set_visible(pod.window, FALSE);
	g_main_loop_quit(pod.loop);
	return TRUE;
}

static void zoomClicked(GtkButton *button, gpointer data) {
	runAction(g_object_get_data(G_OBJECT(button), "action"));
}

static void addZoomButton(GtkWidget *button, const char *action) {
	g_object_set_data(G_OBJECT(button), "action", (gpointer)action);
	gtk_box_append(GTK_BOX(pod.line), button);
}

static void addZoom(void) {
	GCallback clicked = G_CALLBACK(zoomClicked);
	pod.zoomPercent = gtk_button_new_with_label("100%");
	gtk_widget_add_css_class(pod.zoomPercent, "percent");
	gtk_widget_set_focusable(pod.zoomPercent, FALSE);
	gtk_widget_set_tooltip_text(pod.zoomPercent, "Back to 100%");
	g_signal_connect(pod.zoomPercent, "clicked", clicked, NULL);

	addZoomButton(iconButton("list-remove-symbolic", "Zoom out", clicked), "zoom_out");
	addZoomButton(pod.zoomPercent, "zoom_reset");
	addZoomButton(iconButton("list-add-symbolic", "Zoom in", clicked), "zoom_in");
}

static void buildLine(void) {
	pod.line = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_widget_add_css_class(pod.line, "dolphin-bar");
	gtk_widget_add_css_class(pod.line, "dolphin-line");

	pod.modeLabel = gtk_label_new("");
	gtk_label_set_xalign(GTK_LABEL(pod.modeLabel), 0);
	gtk_widget_add_css_class(pod.modeLabel, "dolphin-mode");

	pod.entry = gtk_entry_new();
	gtk_entry_set_has_frame(GTK_ENTRY(pod.entry), FALSE);
	gtk_entry_set_input_purpose(GTK_ENTRY(pod.entry), GTK_INPUT_PURPOSE_URL);
	gtk_accessible_update_property(GTK_ACCESSIBLE(pod.entry), GTK_ACCESSIBLE_PROPERTY_LABEL, "Address", -1);
	g_signal_connect(pod.entry, "activate", G_CALLBACK(addressSubmitted), NULL);
	g_signal_connect(pod.entry, "changed", G_CALLBACK(addressChanged), NULL);
	GtkEventController *focus = gtk_event_controller_focus_new();
	g_signal_connect(focus, "enter", G_CALLBACK(addressFocused), NULL);
	g_signal_connect(focus, "leave", G_CALLBACK(addressLeft), NULL);
	gtk_widget_add_controller(pod.entry, focus);

	pod.message = gtk_label_new("");
	gtk_label_set_xalign(GTK_LABEL(pod.message), 0);
	gtk_label_set_ellipsize(GTK_LABEL(pod.message), PANGO_ELLIPSIZE_END);
	gtk_widget_add_css_class(pod.message, "dolphin-message");

	pod.address = gtk_stack_new();
	gtk_stack_add_child(GTK_STACK(pod.address), pod.entry);
	gtk_stack_add_child(GTK_STACK(pod.address), pod.message);
	gtk_widget_set_hexpand(pod.address, TRUE);
	gtk_widget_add_css_class(pod.address, "dolphin-address");

	pod.sideLabel = gtk_label_new("");
	gtk_label_set_xalign(GTK_LABEL(pod.sideLabel), 1);
	gtk_widget_add_css_class(pod.sideLabel, "dolphin-side");

	gtk_box_append(GTK_BOX(pod.line), pod.modeLabel);
	gtk_box_append(GTK_BOX(pod.line), pod.address);
	gtk_box_append(GTK_BOX(pod.line), pod.sideLabel);
	addZoom();
}

static void activeChanged(GObject *window, GParamSpec *property, gpointer data) {
	if (pod.ready && gtk_window_is_active(GTK_WINDOW(window))) {
		podFocused();
	}
}

static void buildWindow(void) {
	pod.window = gtk_window_new();
	gtk_window_set_title(GTK_WINDOW(pod.window), "Dolphin");
	gtk_window_set_icon_name(GTK_WINDOW(pod.window), APP_ID);
	gtk_window_set_default_size(GTK_WINDOW(pod.window), 1200, 800);
	gtk_widget_set_size_request(pod.window, 320, 200);
	gtk_widget_add_css_class(pod.window, "dolphin");
	g_signal_connect(pod.window, "close-request", G_CALLBACK(windowClosed), NULL);
	g_signal_connect(pod.window, "notify::is-active", G_CALLBACK(activeChanged), NULL);

	GtkEventController *keys = gtk_event_controller_key_new();
	gtk_event_controller_set_propagation_phase(keys, GTK_PHASE_CAPTURE);
	g_signal_connect(keys, "key-pressed", G_CALLBACK(keyPressed), NULL);
	gtk_widget_add_controller(pod.window, keys);
	GtkGesture *click = gtk_gesture_click_new();
	gtk_event_controller_set_propagation_phase(GTK_EVENT_CONTROLLER(click), GTK_PHASE_CAPTURE);
	g_signal_connect(click, "pressed", G_CALLBACK(mousePressed), NULL);
	gtk_widget_add_controller(pod.window, GTK_EVENT_CONTROLLER(click));

	pod.tabItems = g_ptr_array_new();
	pod.strip = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
	gtk_widget_set_layout_manager(pod.strip, gtk_custom_layout_new(NULL, measureStrip, layoutStrip));
	gtk_widget_set_overflow(pod.strip, GTK_OVERFLOW_HIDDEN);
	gtk_widget_add_css_class(pod.strip, "dolphin-bar");
	gtk_widget_set_visible(pod.strip, FALSE);
	pod.plus = iconButton("list-add-symbolic", "New tab", G_CALLBACK(plusClicked));
	gtk_widget_set_parent(pod.plus, pod.strip);

	pod.pages = gtk_stack_new();
	gtk_widget_set_vexpand(pod.pages, TRUE);
	gtk_widget_add_css_class(pod.pages, "dolphin-pages");
	buildLine();

	pod.rows = g_ptr_array_new();
	pod.picked = -1;
	pod.suggestions = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	gtk_widget_add_css_class(pod.suggestions, "dolphin-bar");
	gtk_widget_add_css_class(pod.suggestions, "dolphin-suggestions");
	gtk_widget_set_valign(pod.suggestions, GTK_ALIGN_END);
	gtk_widget_set_visible(pod.suggestions, FALSE);
	GtkWidget *overlay = gtk_overlay_new();
	gtk_overlay_set_child(GTK_OVERLAY(overlay), pod.pages);
	gtk_overlay_add_overlay(GTK_OVERLAY(overlay), pod.suggestions);

	GtkWidget *content = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
	gtk_box_append(GTK_BOX(content), pod.strip);
	gtk_box_append(GTK_BOX(content), overlay);
	gtk_box_append(GTK_BOX(content), pod.line);
	gtk_window_set_child(GTK_WINDOW(pod.window), content);
}

static gboolean sameOrigin(const char *a, const char *b) {
	GUri *first = g_uri_parse(chars(a), G_URI_FLAGS_PARSE_RELAXED, NULL);
	GUri *second = g_uri_parse(chars(b), G_URI_FLAGS_PARSE_RELAXED, NULL);
	gboolean same = first && second && g_str_equal(g_uri_get_scheme(first), g_uri_get_scheme(second)) &&
		g_strcmp0(g_uri_get_host(first), g_uri_get_host(second)) == 0 && g_uri_get_port(first) == g_uri_get_port(second);
	g_clear_pointer(&first, g_uri_unref);
	g_clear_pointer(&second, g_uri_unref);
	return same;
}

static void setPageURL(Tab *tab, const char *url) {
	char *copy = g_strdup(url);
	g_free(tab->pageURL);
	tab->pageURL = copy;
}

static void urlChanged(WebKitWebView *web, GParamSpec *property, gpointer data) {
	Tab *tab = data;
	const char *url = webkit_web_view_get_uri(web);
	if (sameOrigin(url, tab->pageURL)) {
		setPageURL(tab, url);
		showPageURL(tab);
	}
}

static void titleChanged(WebKitWebView *web, GParamSpec *property, gpointer data) {
	podTitleChange(((Tab *)data)->id, chars(webkit_web_view_get_title(web)));
}

static void loadingChanged(WebKitWebView *web, GParamSpec *property, gpointer data) {
	podTabEvent(webkit_web_view_is_loading(web) ? "loading" : "loaded", ((Tab *)data)->id);
}

static void emptyPageChecked(GObject *web, GAsyncResult *result, gpointer data) {
	JSCValue *isEmpty = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(web), result, NULL);
	Tab *tab = tabWithID(GPOINTER_TO_INT(data));
	if (isEmpty && tab && jsc_value_to_boolean(isEmpty) && !webkit_web_view_is_loading(tab->web) &&
	    tab->shownStatus >= firstErrorStatus) {
		tab->status = tab->shownStatus;
		showProblem(tab, "status", NULL, tab->pageURL, FALSE);
	}
	g_clear_object(&isEmpty);
}

static void loadChanged(WebKitWebView *web, WebKitLoadEvent event, gpointer data) {
	Tab *tab = data;
	switch (event) {
		case WEBKIT_LOAD_STARTED:
			tab->status = 0;
			break;
		case WEBKIT_LOAD_REDIRECTED:
			break;
		case WEBKIT_LOAD_COMMITTED:
			tab->shownStatus = tab->showingError ? 0 : tab->status;
			tab->showingError = FALSE;
			setPageURL(tab, webkit_web_view_get_uri(web));
			podTabEvent("mode_keys", tab->id);
			showPageURL(tab);
			break;
		case WEBKIT_LOAD_FINISHED:
			if (tab->shownStatus >= firstErrorStatus) {
				webkit_web_view_evaluate_javascript(web,
					"!document.scripts.length && !document.body?.textContent.trim() && "
					"[...document.body?.children ?? []].every(el => el.localName === 'pre')",
					-1, SCRIPT_WORLD, NULL, NULL, emptyPageChecked, GINT_TO_POINTER(tab->id));
			}
			break;
	}
}

static void showProblem(Tab *tab, char *kind, const char *detail, const char *url, gboolean needsHTTP) {
	gboolean requiresHTTPS = podRequiresHTTPS(chars(url));
	char *address = requiresHTTPS && g_ascii_strncasecmp(url, "http://", 7) == 0
		? g_strconcat("https://", url + 7, NULL)
		: g_strdup(chars(url));
	char *html = podProblemPage(kind, address, chars(detail), (int)tab->status, needsHTTP && requiresHTTPS);
	tab->showingError = TRUE;
	webkit_web_view_load_alternate_html(tab->web, html, address, address);
	free(html);
	g_free(address);
}

static gboolean isSilent(GError *error) {
	return g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED) ||
		g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_CANNOT_SHOW_URI) ||
		g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE) ||
		g_error_matches(error, WEBKIT_MEDIA_ERROR, WEBKIT_MEDIA_ERROR_WILL_HANDLE_LOAD);
}

static char *problemKind(GError *error) {
	if (error->domain == WEBKIT_POLICY_ERROR) {
		return error->code == webKitContentBlocked ? "blocked" : "other";
	}
	if (g_error_matches(error, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_FILE_DOES_NOT_EXIST) ||
	    g_error_matches(error, G_IO_ERROR, G_IO_ERROR_NOT_FOUND)) {
		return "no_file";
	}
	if (!g_network_monitor_get_network_available(g_network_monitor_get_default())) {
		return "offline";
	}
	if (error->domain == G_RESOLVER_ERROR) {
		return "no_site";
	}
	if (error->domain == G_TLS_ERROR) {
		return "unsafe";
	}
	if (g_str_equal(g_quark_to_string(error->domain), "soup-session-error-quark")) {
		return strstr(error->message, "redirect") ? "redirects" : "lost";
	}
	if (error->domain != G_IO_ERROR) {
		return "other";
	}
	switch (error->code) {
		case G_IO_ERROR_CONNECTION_REFUSED:
		case G_IO_ERROR_HOST_UNREACHABLE:
		case G_IO_ERROR_NETWORK_UNREACHABLE:
			return "no_answer";
		case G_IO_ERROR_TIMED_OUT:
			return "timeout";
		case G_IO_ERROR_CONNECTION_CLOSED:
		case G_IO_ERROR_PARTIAL_INPUT:
			return "lost";
		default:
			return "other";
	}
}

static gboolean mustUpgrade(const char *url) {
	return g_ascii_strncasecmp(url, "http://", 7) == 0 && podRequiresHTTPS(chars(url));
}

static gboolean loadFailed(WebKitWebView *web, WebKitLoadEvent event, char *url, GError *error, gpointer data) {
	Tab *tab = data;
	gboolean refused = g_error_matches(error, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE);
	if (refused && mustUpgrade(url)) {
		upgrade(tab, url);
		return TRUE;
	}
	if (tab->showingError || isSilent(error)) {
		showPageURL(tab);
		return TRUE;
	}
	char *kind = problemKind(error);
	showProblem(tab, kind, error->message, url, g_str_equal(kind, "no_answer") || g_str_equal(kind, "unsafe"));
	return TRUE;
}

static gboolean certificateFailed(WebKitWebView *web, char *url, GTlsCertificate *certificate, GTlsCertificateFlags problems,
                                  gpointer data) {
	const char *reason = problems & G_TLS_CERTIFICATE_EXPIRED ? "Its certificate has expired."
		: problems & G_TLS_CERTIFICATE_BAD_IDENTITY ? "Its certificate belongs to another site."
		: problems & G_TLS_CERTIFICATE_REVOKED ? "Its certificate was withdrawn."
		: problems & G_TLS_CERTIFICATE_UNKNOWN_CA ? "Nobody this computer trusts has signed its certificate."
		: "Its certificate is not valid.";
	showProblem(data, "unsafe", reason, url, FALSE);
	return TRUE;
}

static void setBarsVisible(gboolean visible) {
	gtk_widget_set_visible(pod.line, visible);
	gtk_widget_set_visible(pod.strip, visible && pod.tabItems->len > 1);
}

static void leaveFullscreen(void) {
	if (!pod.fullscreen) {
		return;
	}
	WebKitWebView *web = pod.fullscreen->web;
	pod.fullscreen = NULL;
	setBarsVisible(TRUE);
	gtk_window_unfullscreen(GTK_WINDOW(pod.window));
	webkit_web_view_evaluate_javascript(web, "document.exitFullscreen()", -1, NULL, NULL, NULL, NULL, NULL);
}

static void webProcessStopped(WebKitWebView *web, WebKitWebProcessTerminationReason reason, gpointer data) {
	Tab *tab = data;
	if (tab == pod.fullscreen) {
		leaveFullscreen();
	}
	if (tab->pageURL) {
		showProblem(tab, "crashed", NULL, tab->pageURL, FALSE);
	}
}

static void upgrade(Tab *tab, const char *url) {
	if (++tab->upgrades > maxUpgrades) {
		tab->upgrades = 0;
		showProblem(tab, "http_only", NULL, url, TRUE);
		return;
	}
	char *secure = g_strconcat("https://", url + 7, NULL);
	later(tab->id, NULL, secure);
	g_free(secure);
}

static gboolean isClickedLink(WebKitNavigationAction *action) {
	return webkit_navigation_action_is_user_gesture(action) && !webkit_navigation_action_is_redirect(action) &&
		webkit_navigation_action_get_navigation_type(action) == WEBKIT_NAVIGATION_TYPE_LINK_CLICKED;
}

static gboolean decideNavigation(Tab *tab, WebKitPolicyDecision *decision) {
	WebKitNavigationAction *action =
		webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(decision));
	WebKitURIRequest *request = webkit_navigation_action_get_request(action);
	const char *url = webkit_uri_request_get_uri(request);
	if (podTakeCommand(chars(url))) {
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}

	if (webkit_navigation_action_is_user_gesture(action) && !webkit_navigation_action_is_redirect(action)) {
		tab->upgrades = 0;
	}

	gboolean wantsNewTab = webkit_navigation_action_get_mouse_button(action) == GDK_BUTTON_MIDDLE ||
		(webkit_navigation_action_get_modifiers(action) & GDK_CONTROL_MASK);
	if (wantsNewTab && isClickedLink(action)) {
		webkit_policy_decision_ignore(decision);
		int opened = podNewTab();
		podTabEvent("opened_in_background", opened);
		webkit_web_view_load_request(tabWithID(opened)->web, request);
		return TRUE;
	}

	if (mustUpgrade(url)) {
		webkit_policy_decision_ignore(decision);
		if (isClickedLink(action)) {
			upgrade(tab, url);
		}
		return TRUE;
	}
	return FALSE;
}

static gboolean isAttachment(WebKitURIResponse *response) {
	SoupMessageHeaders *headers = webkit_uri_response_get_http_headers(response);
	const char *use = headers ? soup_message_headers_get_one(headers, "Content-Disposition") : NULL;
	return use && g_ascii_strncasecmp(use, "attachment", strlen("attachment")) == 0;
}

static gboolean decideResponse(Tab *tab, WebKitPolicyDecision *decision) {
	WebKitResponsePolicyDecision *answer = WEBKIT_RESPONSE_POLICY_DECISION(decision);
	gboolean canShow = webkit_response_policy_decision_is_mime_type_supported(answer);
	WebKitURIResponse *response = webkit_response_policy_decision_get_response(answer);
	const char *url = webkit_uri_response_get_uri(response);
	if (webkit_response_policy_decision_is_main_frame_main_resource(answer)) {
		tab->status = webkit_uri_response_get_status_code(response);
		if (!canShow && tab->status >= firstErrorStatus) {
			webkit_policy_decision_ignore(decision);
			showProblem(tab, "status", NULL, url, FALSE);
			return TRUE;
		}
	}
	if (canShow && !isAttachment(response)) {
		webkit_policy_decision_use(decision);
	} else if (mustUpgrade(url)) {
		podShowMessage("Not downloaded, because the site only offers this file over http", true);
		webkit_policy_decision_ignore(decision);
	} else {
		webkit_policy_decision_download(decision);
	}
	return TRUE;
}

static gboolean decidePolicy(WebKitWebView *web, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type,
                             gpointer data) {
	switch (type) {
		case WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION:
			return decideNavigation(data, decision);
		case WEBKIT_POLICY_DECISION_TYPE_RESPONSE:
			return decideResponse(data, decision);
		default:
			return FALSE;
	}
}

static void messageReceived(WebKitUserContentManager *content, JSCValue *value, gpointer data) {
	Tab *tab = data;
	if (!jsc_value_is_string(value)) {
		return;
	}
	char *words = jsc_value_to_string(value);
	if (g_str_has_prefix(words, "mode_")) {
		podTabEvent(words, tab->id);
	} else if (tab == pod.active) {
		later(0, words, NULL);
	}
	g_free(words);
}

static gboolean fullscreenEntered(WebKitWebView *web, gpointer data) {
	if (data != pod.active) {
		return TRUE;
	}
	pod.fullscreen = data;
	setBarsVisible(FALSE);
	return FALSE;
}

static gboolean fullscreenLeft(WebKitWebView *web, gpointer data) {
	pod.fullscreen = NULL;
	setBarsVisible(TRUE);
	return FALSE;
}

static void findFailed(WebKitFindController *finder, gpointer data) {
	if (data == pod.active) {
		char *words = g_strdup_printf("Not found: %s", webkit_find_controller_get_search_text(finder));
		podShowMessage(words, true);
		g_free(words);
	}
}

static gboolean permissionRequested(WebKitWebView *web, WebKitPermissionRequest *request, gpointer data) {
	if (!WEBKIT_IS_POINTER_LOCK_PERMISSION_REQUEST(request) || data != pod.active) {
		return FALSE;
	}
	webkit_permission_request_allow(request);
	podShowMessage("Press Esc to get the mouse back", false);
	return TRUE;
}

static void pageClosed(WebKitWebView *web, gpointer data) {
	later(((Tab *)data)->id, "closed", NULL);
}

static Tab *addTab(WebKitWebView *opener);

static WebKitWebView *tabRequested(WebKitWebView *web, WebKitNavigationAction *action, gpointer data) {
	Tab *tab = addTab(web);
	podTabEvent("opened", tab->id);
	focusPage();
	return tab->web;
}

static void addScript(WebKitUserContentManager *content, const char *source, const char *world) {
	if (!source) {
		return;
	}
	WebKitUserScript *script = world
		? webkit_user_script_new_for_world(source, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
		                                   WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, world, NULL, NULL)
		: webkit_user_script_new(source, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
		                         WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
	webkit_user_content_manager_add_script(content, script);
	webkit_user_script_unref(script);
}

static void useFilters(WebKitUserContentManager *content) {
	webkit_user_content_manager_remove_all_filters(content);
	for (guint i = 0; i < pod.filters->len; i++) {
		webkit_user_content_manager_add_filter(content, g_ptr_array_index(pod.filters, i));
	}
}

static void useScripts(WebKitUserContentManager *content) {
	webkit_user_content_manager_remove_all_scripts(content);
	addScript(content, pod.keyScript, SCRIPT_WORLD);
	addScript(content, pod.pageScript, NULL);
}

static void giveView(Tab *tab, WebKitWebView *opener) {
	WebKitUserContentManager *content = webkit_user_content_manager_new();
	g_signal_connect(content, "script-message-received::dolphin", G_CALLBACK(messageReceived), tab);
	webkit_user_content_manager_register_script_message_handler(content, "dolphin", SCRIPT_WORLD);
	useScripts(content);
	useFilters(content);

	tab->web = opener
		? g_object_new(WEBKIT_TYPE_WEB_VIEW, "related-view", opener, "user-content-manager", content, NULL)
		: g_object_new(WEBKIT_TYPE_WEB_VIEW, "network-session", pod.session, "settings", pod.settings,
		               "user-content-manager", content, NULL);
	g_object_unref(content);

	g_signal_connect(tab->web, "notify::uri", G_CALLBACK(urlChanged), tab);
	g_signal_connect(tab->web, "notify::title", G_CALLBACK(titleChanged), tab);
	g_signal_connect(tab->web, "notify::is-loading", G_CALLBACK(loadingChanged), tab);
	g_signal_connect(tab->web, "load-changed", G_CALLBACK(loadChanged), tab);
	g_signal_connect(tab->web, "load-failed", G_CALLBACK(loadFailed), tab);
	g_signal_connect(tab->web, "load-failed-with-tls-errors", G_CALLBACK(certificateFailed), tab);
	g_signal_connect(tab->web, "web-process-terminated", G_CALLBACK(webProcessStopped), tab);
	g_signal_connect(tab->web, "decide-policy", G_CALLBACK(decidePolicy), tab);
	g_signal_connect(tab->web, "create", G_CALLBACK(tabRequested), tab);
	g_signal_connect(tab->web, "permission-request", G_CALLBACK(permissionRequested), tab);
	g_signal_connect(tab->web, "close", G_CALLBACK(pageClosed), tab);
	g_signal_connect(tab->web, "enter-fullscreen", G_CALLBACK(fullscreenEntered), tab);
	g_signal_connect(tab->web, "leave-fullscreen", G_CALLBACK(fullscreenLeft), tab);
	g_signal_connect(webkit_web_view_get_find_controller(tab->web), "failed-to-find-text", G_CALLBACK(findFailed), tab);

	gtk_stack_add_child(GTK_STACK(pod.pages), GTK_WIDGET(tab->web));
}

static Tab *addTab(WebKitWebView *opener) {
	Tab *tab = g_new0(Tab, 1);
	tab->id = ++pod.lastTab;
	giveView(tab, opener);
	g_hash_table_insert(pod.tabs, GINT_TO_POINTER(tab->id), tab);
	return tab;
}

static void retire(WebKitWebView *web, Tab *tab) {
	g_signal_handlers_disconnect_by_data(web, tab);
	g_signal_handlers_disconnect_by_data(webkit_web_view_get_user_content_manager(web), tab);
	g_signal_handlers_disconnect_by_data(webkit_web_view_get_find_controller(web), tab);
	webkit_web_view_stop_loading(web);
	gtk_stack_remove(GTK_STACK(pod.pages), GTK_WIDGET(web));
}

static void replaceView(Tab *tab) {
	WebKitWebView *old = tab->web;
	WebKitWebViewSessionState *state = tab->pageURL ? webkit_web_view_get_session_state(old) : NULL;
	gboolean focused = gtk_widget_has_focus(GTK_WIDGET(old));
	giveView(tab, NULL);
	webkit_web_view_set_zoom_level(tab->web, webkit_web_view_get_zoom_level(old));
	if (tab == pod.active) {
		gtk_stack_set_visible_child(GTK_STACK(pod.pages), GTK_WIDGET(tab->web));
	}
	if (focused) {
		gtk_widget_grab_focus(GTK_WIDGET(tab->web));
	}
	retire(old, tab);
	if (state) {
		webkit_web_view_restore_session_state(tab->web, state);
		webkit_web_view_session_state_unref(state);
		WebKitBackForwardListItem *item = webkit_back_forward_list_get_current_item(webkit_web_view_get_back_forward_list(tab->web));
		if (item) {
			webkit_web_view_go_to_back_forward_list_item(tab->web, item);
		}
	}
}

static void ownPageRequested(WebKitURISchemeRequest *request, gpointer data) {
	char *html = podPage(chars(webkit_uri_scheme_request_get_uri(request)));
	gsize length = strlen(html);
	if (length == 0) {
		GError *error = g_error_new_literal(WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_FILE_DOES_NOT_EXIST, "No such page");
		webkit_uri_scheme_request_finish_error(request, error);
		g_error_free(error);
	} else {
		GInputStream *page = g_memory_input_stream_new_from_data(g_strdup(html), (gssize)length, g_free);
		webkit_uri_scheme_request_finish(request, page, (gint64)length, "text/html; charset=utf-8");
		g_object_unref(page);
	}
	free(html);
}

static void oldFilterRemoved(GObject *store, GAsyncResult *result, gpointer data) {
	webkit_user_content_filter_store_remove_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result, NULL);
}

static void oldFiltersListed(GObject *store, GAsyncResult *result, gpointer data) {
	char **names = webkit_user_content_filter_store_fetch_identifiers_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result);
	for (char **name = names; name && *name; name++) {
		if (!*pod.filterID || !g_str_has_prefix(*name, pod.filterID)) {
			webkit_user_content_filter_store_remove(WEBKIT_USER_CONTENT_FILTER_STORE(store), *name, NULL, oldFilterRemoved, NULL);
		}
	}
	g_strfreev(names);
}

static void finishFilters(void) {
	if (pod.newFilters->len > 0 || !pod.filterFailed) {
		g_ptr_array_unref(pod.filters);
		pod.filters = g_steal_pointer(&pod.newFilters);
		GHashTableIter tabs;
		gpointer tab;
		g_hash_table_iter_init(&tabs, pod.tabs);
		while (g_hash_table_iter_next(&tabs, NULL, &tab)) {
			useFilters(webkit_web_view_get_user_content_manager(((Tab *)tab)->web));
		}
		webkit_user_content_filter_store_fetch_identifiers(pod.filterStore, NULL, oldFiltersListed, NULL);
	}
	g_clear_pointer(&pod.newFilters, g_ptr_array_unref);
	pod.filtersDone(!pod.filterFailed);
}

static void prepareFilters(void) {
	g_clear_pointer(&pod.newFilters, g_ptr_array_unref);
	if (!pod.ready) {
		gtk_window_set_focus(GTK_WINDOW(pod.window), NULL);
		pod.editing = FALSE;
	}
	podShowMessage("Preparing the ad blocker, this takes a few seconds", false);
	podPrepareRules();
}

static void takeFilter(WebKitUserContentFilter *filter) {
	if (filter) {
		g_ptr_array_add(pod.newFilters, filter);
	} else {
		pod.filterFailed = TRUE;
	}
	if (--pod.pendingFilters > 0) {
		return;
	}
	if (pod.filterFailed && !pod.compilingFilters) {
		prepareFilters();
	} else {
		finishFilters();
	}
}

static void filterSaved(GObject *store, GAsyncResult *result, gpointer data) {
	GError *error = NULL;
	WebKitUserContentFilter *filter =
		webkit_user_content_filter_store_save_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result, &error);
	if (error) {
		g_printerr("dolphin: ad blocker error: %s\n", error->message);
		g_error_free(error);
	}
	takeFilter(filter);
}

static void filterLoaded(GObject *store, GAsyncResult *result, gpointer data) {
	takeFilter(webkit_user_content_filter_store_load_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result, NULL));
}

static void collectFilters(int parts, gboolean compile) {
	pod.newFilters = g_ptr_array_new_with_free_func((GDestroyNotify)webkit_user_content_filter_unref);
	pod.pendingFilters = parts;
	pod.compilingFilters = compile;
	pod.filterFailed = FALSE;
	if (parts == 0) {
		finishFilters();
		return;
	}
	for (int part = 0; part < parts; part++) {
		char *name = g_strdup_printf("%s-%d-%d", pod.filterID, part, parts);
		if (compile) {
			char *rules = podRules(part);
			GBytes *source = g_bytes_new_with_free_func(rules, strlen(rules), free, rules);
			webkit_user_content_filter_store_save(pod.filterStore, name, source, NULL, filterSaved, NULL);
			g_bytes_unref(source);
		} else {
			webkit_user_content_filter_store_load(pod.filterStore, name, NULL, filterLoaded, NULL);
		}
		g_free(name);
	}
}

static void savedFiltersListed(GObject *store, GAsyncResult *result, gpointer data) {
	char **names = webkit_user_content_filter_store_fetch_identifiers_finish(WEBKIT_USER_CONTENT_FILTER_STORE(store), result);
	int parts = 0, found = 0;
	for (char **name = names; name && *name; name++) {
		if (g_str_has_prefix(*name, pod.filterID)) {
			parts = atoi(strrchr(*name, '-') + 1);
			found++;
		}
	}
	g_strfreev(names);
	if (parts > 0 && found == parts) {
		collectFilters(parts, FALSE);
	} else {
		prepareFilters();
	}
}

static void applyFilters(FiltersDone done) {
	pod.filtersDone = done;
	if (!*pod.filterID) {
		collectFilters(0, FALSE);
		return;
	}
	webkit_user_content_filter_store_fetch_identifiers(pod.filterStore, NULL, savedFiltersListed, NULL);
}

static void becomeReady(gboolean ok) {
	pod.ready = TRUE;
	clearMessage();
	podReady();
}

static void reportFilters(gboolean ok) {
	podTabEvent(ok ? "filters_ready" : "filters_failed", 0);
}

static gboolean placeDownload(WebKitDownload *download, const char *name, gpointer data) {
	const char *url = chars(webkit_uri_request_get_uri(webkit_download_get_request(download)));
	WebKitURIResponse *response = webkit_download_get_response(download);
	if (mustUpgrade(url) || (response && mustUpgrade(chars(webkit_uri_response_get_uri(response))))) {
		g_object_set_data(G_OBJECT(download), "number", GINT_TO_POINTER(refusedDownload));
		podShowMessage("Not downloaded, because the site only offers this file over http", true);
		webkit_download_cancel(download);
		return TRUE;
	}
	const char *known = g_get_user_special_dir(G_USER_DIRECTORY_DOWNLOAD);
	char *folder = known ? g_strdup(known) : g_build_filename(g_get_home_dir(), "Downloads", NULL);
	char *path;
	int number = podStartDownload(chars(url), chars(name), folder, &path);
	g_free(folder);
	g_object_set_data(G_OBJECT(download), "number", GINT_TO_POINTER(number));
	g_hash_table_insert(pod.downloads, GINT_TO_POINTER(number), g_object_ref(download));
	webkit_download_set_destination(download, path);
	free(path);
	return TRUE;
}

static void endDownload(WebKitDownload *download, const char *problem) {
	gpointer number = g_object_get_data(G_OBJECT(download), "number");
	if (g_hash_table_contains(pod.downloads, number)) {
		gint64 size = (gint64)webkit_download_get_received_data_length(download);
		g_hash_table_remove(pod.downloads, number);
		podDownloadEnded(GPOINTER_TO_INT(number), size, chars(problem));
	} else if (!number && *problem) {
		char *words = g_strconcat("Could not download the file. ", problem, NULL);
		podShowMessage(words, true);
		g_free(words);
	}
}

static void downloadFailed(WebKitDownload *download, GError *error, gpointer data) {
	endDownload(download, error->message);
}

static void downloadFinished(WebKitDownload *download, gpointer data) {
	endDownload(download, "");
}

static void downloadStarted(WebKitNetworkSession *session, WebKitDownload *download, gpointer data) {
	g_signal_connect(download, "decide-destination", G_CALLBACK(placeDownload), NULL);
	g_signal_connect(download, "failed", G_CALLBACK(downloadFailed), NULL);
	g_signal_connect(download, "finished", G_CALLBACK(downloadFinished), NULL);

	WebKitWebView *web = webkit_download_get_web_view(download);
	GHashTableIter tabs;
	gpointer tab;
	g_hash_table_iter_init(&tabs, pod.tabs);
	while (web && g_hash_table_size(pod.tabs) > 1 && g_hash_table_iter_next(&tabs, NULL, &tab)) {
		if (((Tab *)tab)->web == web && !((Tab *)tab)->pageURL) {
			later(((Tab *)tab)->id, "closed", NULL);
		}
	}
}

static gboolean start(gpointer data) {
	applyFilters(becomeReady);
	return G_SOURCE_REMOVE;
}

static WebKitNetworkSession *savedSession(const char *dataDir) {
	char *cache = g_build_filename(dataDir, "cache", NULL);
	WebKitNetworkSession *session = webkit_network_session_new(dataDir, cache);
	g_free(cache);
	return session;
}

static void openSession(const char *dataDir, const char *cookies) {
	char *saved = g_build_filename(dataDir, "cookies.sqlite", NULL);
	if (g_str_equal(cookies, "persistent")) {
		pod.session = savedSession(dataDir);
		webkit_cookie_manager_set_persistent_storage(webkit_network_session_get_cookie_manager(pod.session), saved,
		                                             WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE);
	} else {
		pod.session = webkit_network_session_new_ephemeral();
		for (const char **end = (const char *[]){"", "-wal", "-shm", NULL}; *end; end++) {
			char *file = g_strconcat(saved, *end, NULL);
			g_unlink(file);
			g_free(file);
		}
	}
	if (g_str_equal(cookies, "none")) {
		webkit_cookie_manager_set_accept_policy(webkit_network_session_get_cookie_manager(pod.session),
		                                        WEBKIT_COOKIE_POLICY_ACCEPT_NEVER);
	}
	g_signal_connect(pod.session, "download-started", G_CALLBACK(downloadStarted), NULL);
	g_free(saved);
}

static void wiped(GObject *manager, GAsyncResult *result, gpointer data) {
	webkit_website_data_manager_clear_finish(WEBKIT_WEBSITE_DATA_MANAGER(manager), result, NULL);
	g_main_loop_quit(data);
	g_main_loop_unref(data);
}

static gboolean stopWaiting(gpointer data) {
	g_main_loop_quit(data);
	return G_SOURCE_CONTINUE;
}

static void wipeVisitedSites(WebKitNetworkSession *session) {
	GMainLoop *wait = g_main_loop_new(NULL, FALSE);
	guint timer = g_timeout_add(wipeTimeout, stopWaiting, wait);
	webkit_website_data_manager_clear(webkit_network_session_get_website_data_manager(session),
	                                  WEBKIT_WEBSITE_DATA_ITP | WEBKIT_WEBSITE_DATA_HSTS_CACHE, 0, NULL, wiped,
	                                  g_main_loop_ref(wait));
	g_main_loop_run(wait);
	g_source_remove(timer);
	g_main_loop_unref(wait);
}

void podSetLook(const char *theme, const char *font, int size, const char *colors) {
	g_free(look.theme);
	g_free(look.font);
	g_strfreev(look.colors);
	look.theme = g_strdup(theme);
	look.font = g_strdup(font);
	look.size = size;
	look.colors = g_strsplit(colors, " ", -1);
	for (char **color = look.colors; *color; color++) {
		char *hex = g_strconcat("#", *color, NULL);
		g_free(*color);
		*color = hex;
	}
}

static guint keyNamed(const char *name) {
	static const struct {
		const char *name;
		guint key;
	} named[] = {
		{"tab", GDK_KEY_Tab}, {"enter", GDK_KEY_Return}, {"space", GDK_KEY_space}, {"plus", GDK_KEY_plus}, {"minus", GDK_KEY_minus},
		{"left", GDK_KEY_Left}, {"right", GDK_KEY_Right}, {"up", GDK_KEY_Up}, {"down", GDK_KEY_Down}, {"home", GDK_KEY_Home},
		{"end", GDK_KEY_End}, {"pageup", GDK_KEY_Page_Up}, {"pagedown", GDK_KEY_Page_Down},
	};
	for (guint i = 0; i < G_N_ELEMENTS(named); i++) {
		if (g_str_equal(name, named[i].name)) {
			return named[i].key;
		}
	}
	if (g_utf8_strlen(name, -1) == 1) {
		return gdk_unicode_to_keyval(g_utf8_get_char(name));
	}
	return GDK_KEY_F1 + (guint)atoi(name + 1) - 1;
}

void podSetShortcuts(const char *text) {
	if (look.shortcuts) {
		for (guint i = 0; i < look.shortcuts->len; i++) {
			g_free(g_array_index(look.shortcuts, Shortcut, i).action);
		}
		g_array_unref(look.shortcuts);
	}
	look.shortcuts = g_array_new(FALSE, FALSE, sizeof(Shortcut));
	char **lines = g_strsplit(text, "\n", -1);
	for (char **line = lines; *line; line++) {
		char **parts = g_strsplit(*line, " ", 3);
		if (g_strv_length(parts) == 3) {
			Shortcut shortcut = {atoi(parts[0]) & allHeld, keyNamed(parts[1]), g_strdup(parts[2])};
			g_array_append_val(look.shortcuts, shortcut);
		}
		g_strfreev(parts);
	}
	g_strfreev(lines);
}

void podCreate(const char *dataDir, const char *cookies, bool saveHistory, const char *windowState) {
	g_set_prgname(APP_ID);
	g_set_application_name("Dolphin");
	gtk_init();
	pod.loop = g_main_loop_new(NULL, FALSE);
	pod.tabs = g_hash_table_new(NULL, NULL);
	pod.filters = g_ptr_array_new_with_free_func((GDestroyNotify)webkit_user_content_filter_unref);
	pod.downloads = g_hash_table_new_full(NULL, NULL, NULL, g_object_unref);
	pod.mode = g_strdup("");

	pod.css = gtk_css_provider_new();
	gtk_style_context_add_provider_for_display(gdk_display_get_default(), GTK_STYLE_PROVIDER(pod.css),
	                                           GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
	g_object_get(gtk_settings_get_default(), PREFERS_DARK, &pod.systemDark, NULL);
	useTheme();
	useColors();
	g_signal_connect(gtk_settings_get_default(), "notify::" PREFERS_DARK, G_CALLBACK(useColors), NULL);

	pod.saveHistory = saveHistory;
	if (!saveHistory) {
		WebKitNetworkSession *saved = savedSession(dataDir);
		wipeVisitedSites(saved);
		g_object_unref(saved);
	}
	pod.dataDir = g_strdup(dataDir);
	openSession(dataDir, cookies);
	webkit_web_context_register_uri_scheme(webkit_web_context_get_default(), "dolphin", ownPageRequested, NULL, NULL);
	pod.settings = webkit_settings_new();
	webkit_settings_set_enable_back_forward_navigation_gestures(pod.settings, TRUE);
	buildWindow();
	int width, height, maximized;
	if (sscanf(windowState, "%d %d %d", &width, &height, &maximized) == 3) {
		gtk_window_set_default_size(GTK_WINDOW(pod.window), width, height);
		if (maximized) {
			gtk_window_maximize(GTK_WINDOW(pod.window));
		}
	}
}

void podSetScripts(const char *keys, const char *page) {
	g_free(pod.keyScript);
	g_free(pod.pageScript);
	pod.keyScript = *keys ? g_strdup(keys) : NULL;
	pod.pageScript = *page ? g_strdup(page) : NULL;
	GHashTableIter tabs;
	gpointer tab;
	g_hash_table_iter_init(&tabs, pod.tabs);
	while (g_hash_table_iter_next(&tabs, NULL, &tab)) {
		useScripts(webkit_web_view_get_user_content_manager(((Tab *)tab)->web));
	}
}

void podRunInPages(const char *script, const char *start) {
	GHashTableIter tabs;
	gpointer tab;
	g_hash_table_iter_init(&tabs, pod.tabs);
	while (g_hash_table_iter_next(&tabs, NULL, &tab)) {
		WebKitWebView *web = ((Tab *)tab)->web;
		const char *url = webkit_web_view_get_uri(web);
		if (url && g_str_has_prefix(url, start)) {
			webkit_web_view_evaluate_javascript(web, script, -1, SCRIPT_WORLD, NULL, NULL, NULL, NULL);
		}
	}
}

void podRestyle(void) {
	useTheme();
	useColors();
	while (pod.tabItems->len > 0) {
		gtk_widget_unparent(g_ptr_array_steal_index(pod.tabItems, pod.tabItems->len - 1));
	}
	gtk_widget_queue_resize(pod.strip);
}

void podUseShortcuts(void) {
}

void podSetCookies(const char *cookies) {
	WebKitNetworkSession *old = pod.session;
	leaveFullscreen();
	openSession(pod.dataDir, cookies);
	GList *tabs = g_hash_table_get_values(pod.tabs);
	for (GList *tab = tabs; tab; tab = tab->next) {
		replaceView(tab->data);
	}
	g_list_free(tabs);
	g_object_unref(old);
}

void podSetSaveHistory(bool saveHistory) {
	pod.saveHistory = saveHistory;
}

void podSetFilters(const char *dir, const char *filterID) {
	g_clear_object(&pod.filterStore);
	pod.filterStore = webkit_user_content_filter_store_new(dir);
	g_free(pod.filterID);
	pod.filterID = g_strdup(filterID);
}

void podApplyFilters(void) {
	applyFilters(reportFilters);
}

void podCompileFilters(int parts) {
	collectFilters(parts, TRUE);
}

void podDownloadSize(int number, int64_t *received, int64_t *total) {
	WebKitDownload *download = g_hash_table_lookup(pod.downloads, GINT_TO_POINTER(number));
	WebKitURIResponse *response = download ? webkit_download_get_response(download) : NULL;
	*received = download ? (int64_t)webkit_download_get_received_data_length(download) : 0;
	*total = response ? (int64_t)webkit_uri_response_get_content_length(response) : 0;
}

void podStopDownload(int number) {
	WebKitDownload *download = g_hash_table_lookup(pod.downloads, GINT_TO_POINTER(number));
	if (download) {
		g_object_ref(download);
		g_hash_table_remove(pod.downloads, GINT_TO_POINTER(number));
		webkit_download_cancel(download);
		g_object_unref(download);
	}
}

static GtkFileLauncher *launcherFor(const char *path) {
	GFile *file = g_file_new_for_path(path);
	GtkFileLauncher *launcher = gtk_file_launcher_new(file);
	g_object_unref(file);
	return launcher;
}

void podOpenFile(const char *path) {
	GtkFileLauncher *launcher = launcherFor(path);
	gtk_file_launcher_launch(launcher, GTK_WINDOW(pod.window), NULL, NULL, NULL);
	g_object_unref(launcher);
}

void podShowFile(const char *path) {
	GtkFileLauncher *launcher = launcherFor(path);
	gtk_file_launcher_open_containing_folder(launcher, GTK_WINDOW(pod.window), NULL, NULL, NULL);
	g_object_unref(launcher);
}

void podWake(void) {
	later(0, "wake", NULL);
}

void podRun(void) {
	gtk_window_present(GTK_WINDOW(pod.window));
	g_idle_add(start, NULL);
	g_main_loop_run(pod.loop);
	if (!pod.saveHistory) {
		wipeVisitedSites(pod.session);
	}
}

int podNewTab(void) {
	return addTab(NULL)->id;
}

void podSwitchTab(int id) {
	Tab *next = tabWithID(id);
	if (!next || next == pod.active) {
		return;
	}
	leaveFullscreen();
	pod.typing = FALSE;
	clearMessage();
	pod.active = next;
	gtk_stack_set_visible_child(GTK_STACK(pod.pages), GTK_WIDGET(next->web));
	if (podIsBlank(chars(next->pageURL))) {
		focusAddress();
	} else {
		focusPage();
	}
}

void podCloseTab(int id) {
	Tab *tab = tabWithID(id);
	if (!tab) {
		return;
	}
	if (tab == pod.fullscreen) {
		leaveFullscreen();
	}
	g_hash_table_remove(pod.tabs, GINT_TO_POINTER(id));
	if (tab == pod.active) {
		pod.active = NULL;
	}
	retire(tab->web, tab);
	g_free(tab->pageURL);
	g_free(tab);
	if (g_hash_table_size(pod.tabs) == 0) {
		gtk_window_close(GTK_WINDOW(pod.window));
	}
}

void podUpdateTabs(const char *labels, int active) {
	char **lines = g_strsplit(labels, "\n", -1);
	guint count = g_strv_length(lines);
	while (pod.tabItems->len > count) {
		gtk_widget_unparent(g_ptr_array_steal_index(pod.tabItems, pod.tabItems->len - 1));
	}
	while (pod.tabItems->len < count) {
		addTabItem();
	}
	for (guint i = 0; i < count; i++) {
		GtkWidget *item = g_ptr_array_index(pod.tabItems, i);
		GtkWidget *title = g_object_get_data(G_OBJECT(item), "title");
		char *name = NULL;
		gint64 id = g_ascii_strtoll(lines[i], &name, 10);
		name += *name == ' ';
		g_object_set_data(G_OBJECT(item), "tab", GINT_TO_POINTER((int)id));
		gtk_label_set_text(GTK_LABEL(gtk_button_get_child(GTK_BUTTON(title))), name);
		gtk_widget_set_tooltip_text(title, name);
		setClass(item, "active", i == (guint)active);
	}
	gtk_widget_set_visible(pod.strip, count > 1 && gtk_widget_get_visible(pod.line));
	gtk_widget_queue_allocate(pod.strip);
	g_strfreev(lines);
}

bool podLoadURL(const char *url) {
	if (!pod.active) {
		return true;
	}
	if (!g_uri_peek_scheme(url)) {
		return false;
	}
	pod.active->showingError = FALSE;
	pod.active->upgrades = 0;
	if (mustUpgrade(url)) {
		upgrade(pod.active, url);
	} else {
		webkit_web_view_load_uri(pod.active->web, url);
	}
	if (!podIsBlank(chars(url))) {
		focusPage();
	}
	return true;
}

void podBack(void) {
	webkit_web_view_go_back(pod.active->web);
	focusPage();
}

void podForward(void) {
	webkit_web_view_go_forward(pod.active->web);
	focusPage();
}

void podReload(void) {
	webkit_web_view_reload(pod.active->web);
	focusPage();
}

void podFind(const char *words) {
	focusPage();
	WebKitFindController *finder = webkit_web_view_get_find_controller(pod.active->web);
	if (g_strcmp0(webkit_find_controller_get_search_text(finder), words) == 0) {
		webkit_find_controller_search_next(finder);
		return;
	}
	webkit_find_controller_search(finder, words, WEBKIT_FIND_OPTIONS_CASE_INSENSITIVE | WEBKIT_FIND_OPTIONS_WRAP_AROUND,
	                              G_MAXUINT);
}

void podFocusURLBar(const char *start) {
	clearMessage();
	focusAddress();
	if (*start) {
		setAddress(start);
		pod.typing = TRUE;
		gtk_editable_set_position(GTK_EDITABLE(pod.entry), -1);
	}
}

void podSetZoom(int id, int percent) {
	Tab *tab = tabWithID(id);
	if (tab) {
		webkit_web_view_set_zoom_level(tab->web, percent / 100.0);
	}
}

void podSetStatus(const char *mode, const char *side, int zoom) {
	char *percent = g_strdup_printf("%d%%", zoom);
	gtk_button_set_label(GTK_BUTTON(pod.zoomPercent), percent);
	g_free(percent);
	char *copy = g_strdup(mode);
	g_free(pod.mode);
	pod.mode = copy;
	gtk_label_set_text(GTK_LABEL(pod.sideLabel), side);
	updateLine();
}

void podShowMessage(const char *words, bool isError) {
	gtk_label_set_text(GTK_LABEL(pod.message), words);
	setClass(pod.message, "error", isError);
	updateLine();
}

void podSetURLBar(const char *address) {
	if (!pod.typing && !g_str_equal(address, gtk_editable_get_text(GTK_EDITABLE(pod.entry)))) {
		clearMessage();
		setAddress(address);
	}
}

static GtkWidget *suggestionLabel(const char *words) {
	GtkWidget *label = gtk_label_new(words);
	gtk_label_set_ellipsize(GTK_LABEL(label), PANGO_ELLIPSIZE_END);
	gtk_label_set_xalign(GTK_LABEL(label), 0);
	return label;
}

void podShowSuggestions(const char *text) {
	clearSuggestions();
	if (!pod.editing || !*text) {
		return;
	}
	char **lines = g_strsplit(text, "\n", -1);
	for (char **line = lines; *line; line++) {
		char **parts = g_strsplit(*line, "\t", 2);
		GtkWidget *words = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 12);
		GtkWidget *name = suggestionLabel(*parts[0] ? parts[0] : parts[1]);
		gtk_widget_add_css_class(name, "name");
		gtk_box_append(GTK_BOX(words), name);
		if (*parts[0]) {
			gtk_box_append(GTK_BOX(words), suggestionLabel(parts[1]));
		}
		GtkWidget *row = gtk_button_new();
		gtk_button_set_child(GTK_BUTTON(row), words);
		gtk_widget_set_focusable(row, FALSE);
		g_object_set_data_full(G_OBJECT(row), "address", g_strdup(parts[1]), g_free);
		g_signal_connect(row, "clicked", G_CALLBACK(suggestionClicked), NULL);
		gtk_box_prepend(GTK_BOX(pod.suggestions), row);
		g_ptr_array_add(pod.rows, row);
		g_strfreev(parts);
	}
	g_strfreev(lines);
	setClass(pod.suggestions, "indented", *pod.mode != 0);
	gtk_widget_set_visible(pod.suggestions, TRUE);
}

void podSetTitle(const char *title) {
	gtk_window_set_title(GTK_WINDOW(pod.window), title);
}
