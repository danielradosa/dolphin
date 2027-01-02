"use strict";
if (location.href === "about:blank" && window === top && !opener) {
  addEventListener("DOMContentLoaded", () => {
    document.documentElement.style.cssText = "color-scheme:SCHEME;background:light-dark(LIGHT,DARK)";
  });
}
