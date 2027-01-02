"use strict";
if (location.href === "about:blank" && window === top && !opener) {
  addEventListener("DOMContentLoaded", () => {
    document.documentElement.style.cssText = "color-scheme:light dark;background:light-dark(#ffffff,#1c1c1c)";
  });
}
