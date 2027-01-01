package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

var bindable = []string{
	"scroll_down", "scroll_up", "hints", "hints_new_tab",
	"focus_url", "find", "find_next",
	"new_tab", "close_tab", "reopen_tab", "next_tab", "previous_tab",
	"back", "forward", "reload",
}

func DefaultBinds() map[string]string {
	return map[string]string{
		"j": "scroll_down",
		"k": "scroll_up",
		"f": "hints",
		"F": "hints_new_tab",
		"o": "focus_url",
		"/": "find",
		"n": "find_next",
		"t": "new_tab",
		"x": "close_tab",
		"H": "back",
		"L": "forward",
	}
}

func (t Tide) bind(key, action string) error {
	if utf8.RuneCountInString(key) != 1 {
		return fmt.Errorf("can only bind a single key, not %q", key)
	}
	if action == "none" {
		delete(t.Binds, key)
		return nil
	}
	if !slices.Contains(bindable, action) {
		return fmt.Errorf("unknown action %q, use one of: none, %s", action, strings.Join(bindable, ", "))
	}
	t.Binds[key] = action
	return nil
}

func (t Tide) ownBinds() []string {
	defaults := DefaultBinds()
	var lines []string
	for key, action := range t.Binds {
		if defaults[key] != action {
			lines = append(lines, key+" "+action)
		}
	}
	for key := range defaults {
		if _, ok := t.Binds[key]; !ok {
			lines = append(lines, key+" none")
		}
	}
	slices.Sort(lines)
	return lines
}

func (t Tide) KeyScript(send string) string {
	if !t.LetterKeys {
		return blankScript
	}
	keys, err := json.Marshal(t.Binds)
	if err != nil {
		return ""
	}
	return strings.NewReplacer("SEND", send, "KEYS", string(keys)).Replace(keyScript) + blankScript
}

const blankScript = `"use strict";
if (location.href === "about:blank" && window === top && !opener) {
  addEventListener("DOMContentLoaded", () => {
    document.documentElement.style.cssText = "color-scheme:light dark;background:light-dark(#ffffff,#1c1c1c)";
  });
}
`

const keyScript = `"use strict";
((send, report, expose) => {
  const keys = new Map(Object.entries(KEYS));
  const letters = "asdfghjkl";
  const scrollStep = 80;
  const openWindow = window.open.bind(window);
  const buttonTypes = ["button", "checkbox", "color", "file", "image", "radio", "range", "reset", "submit"];
  const clickable = "a[href], button, input:not([type=hidden]), textarea, select, summary, [onclick], " +
    "[role=button], [role=link], [role=tab], [role=menuitem], [role=checkbox], [contenteditable=''], [contenteditable=true]";
  let hints = null;

  const stop = event => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };

  const isEditable = el => el instanceof HTMLElement && (
    el.isContentEditable || el.localName === "textarea" || el.localName === "select" ||
    (el.localName === "input" && !buttonTypes.includes(el.type)));

  const currentMode = () => {
    if (hints) return "hints";
    let el = document.activeElement;
    while (el?.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;
    if (el?.localName === "iframe" || el?.localName === "frame") return "";
    return isEditable(el) ? "typing" : "keys";
  };

  const reportMode = () => {
    setTimeout(() => {
      const mode = document.hasFocus() ? currentMode() : "";
      if (mode) report(mode);
    }, 0);
  };

  const visibleSpot = el => {
    for (const box of el.getClientRects()) {
      const left = Math.max(box.left, 0), right = Math.min(box.right, innerWidth);
      const top = Math.max(box.top, 0), bottom = Math.min(box.bottom, innerHeight);
      if (right - left < 3 || bottom - top < 3) continue;
      const hit = document.elementFromPoint((left + right) / 2, (top + bottom) / 2);
      if (hit && (el.contains(hit) || hit.contains(el))) return { left, top };
    }
    return null;
  };

  const makeLabels = count => {
    let size = 1;
    while (letters.length ** size < count) size++;
    return Array.from({ length: count }, (_, index) => {
      let label = "";
      for (let n = 0; n < size; n++) {
        label = letters[index % letters.length] + label;
        index = Math.floor(index / letters.length);
      }
      return label;
    });
  };

  const closeHints = () => {
    hints.host.remove();
    hints = null;
    reportMode();
  };

  const showHints = inNewTab => {
    const found = [];
    for (const el of document.querySelectorAll(inNewTab ? "a[href]" : clickable)) {
      const spot = el instanceof HTMLElement && visibleSpot(el);
      if (spot) found.push({ el, spot });
    }
    if (found.length === 0) return;

    const host = document.createElement("div");
    Object.assign(host.style, {
      all: "initial", position: "fixed", inset: "0", zIndex: "2147483647", pointerEvents: "none"
    });
    const root = host.attachShadow({ mode: "closed" });
    const labels = makeLabels(found.length);
    found.forEach((hint, index) => {
      hint.label = labels[index];
      hint.tag = document.createElement("span");
      hint.tag.textContent = hint.label;
      Object.assign(hint.tag.style, {
        position: "absolute", left: hint.spot.left + "px", top: hint.spot.top + "px",
        padding: "1px 4px", border: "1px solid #ffffff", outline: "1px solid #1f1f1f",
        background: "#1f1f1f", color: "#ffffff", font: "500 11px/1.2 system-ui, sans-serif"
      });
      root.append(hint.tag);
    });
    document.documentElement.append(host);
    hints = { host, found, inNewTab, typed: "" };
    reportMode();
  };

  const follow = (el, inNewTab) => {
    if (inNewTab) {
      openWindow(el.href, "_blank", "noopener");
      return;
    }
    el.focus({ preventScroll: true });
    if (!isEditable(el)) el.click();
  };

  const typeHint = key => {
    if (key === "Escape") {
      closeHints();
      return;
    }
    if (key === "Backspace") {
      hints.typed = hints.typed.slice(0, -1);
    } else if (key.length === 1 && letters.includes(key.toLowerCase())) {
      hints.typed += key.toLowerCase();
    } else {
      return;
    }

    const { found, inNewTab, typed } = hints;
    const matching = found.filter(hint => hint.label.startsWith(typed));
    if (matching.length === 0) {
      closeHints();
      return;
    }
    if (matching[0].label === typed) {
      closeHints();
      follow(matching[0].el, inNewTab);
      return;
    }
    for (const hint of found) {
      hint.tag.style.display = matching.includes(hint) ? "block" : "none";
    }
  };

  const scroller = () => {
    const page = document.scrollingElement;
    if (page && page.scrollHeight > innerHeight) return page;
    let el = document.elementFromPoint(innerWidth / 2, innerHeight / 2);
    while (el && !(el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY))) {
      el = el.parentElement;
    }
    return el || page;
  };

  const run = (action, isRepeat) => {
    if (action === "scroll_down" || action === "scroll_up") {
      const top = action === "scroll_down" ? scrollStep : -scrollStep;
      scroller()?.scrollBy({ top, behavior: "instant" });
      return;
    }
    if (isRepeat) return;
    if (action === "hints" || action === "hints_new_tab") {
      showHints(action === "hints_new_tab");
      return;
    }
    send(action);
  };

  addEventListener("keydown", event => {
    if (!event.isTrusted || event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return;
    if (hints) {
      stop(event);
      typeHint(event.key);
      return;
    }
    const target = event.composedPath()[0];
    if (isEditable(target)) {
      if (event.key === "Escape") target.blur();
      return;
    }
    const action = keys.get(event.key);
    if (!action) return;
    stop(event);
    run(action, event.repeat);
  }, true);

  addEventListener("scroll", () => {
    if (hints) closeHints();
  }, true);

  addEventListener("focus", reportMode, true);
  addEventListener("blur", reportMode, true);
  expose(currentMode);
})(SEND);
`
