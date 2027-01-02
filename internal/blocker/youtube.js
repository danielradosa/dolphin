(() => {
  if (!/(^|\.)youtube(-nocookie)?\.com$/.test(location.hostname)) return;

  const adKeys = ["adPlacements", "adSlots", "playerAds", "adBreakHeartbeatParams"];
  const adBoxes = [
    "#masthead-ad", "#player-ads", "ytd-ad-slot-renderer", "ytd-in-feed-ad-layout-renderer",
    "ytd-rich-item-renderer:has(ytd-ad-slot-renderer)",
    "ytd-engagement-panel-section-list-renderer[target-id=engagement-panel-ads]"
  ];
  const waitSize = 200;
  const maxAsks = 10;

  const clean = data => {
    for (const item of Array.isArray(data) ? data : [data]) {
      for (const part of [item, item?.playerResponse]) {
        if (part && typeof part === "object") {
          for (const key of adKeys) delete part[key];
        }
      }
    }
    return data;
  };

  JSON.parse = new Proxy(JSON.parse, {
    apply: (parse, self, args) => clean(Reflect.apply(parse, self, args))
  });
  Response.prototype.json = new Proxy(Response.prototype.json, {
    apply: (json, self, args) => Reflect.apply(json, self, args).then(clean)
  });

  let firstVideo;
  Object.defineProperty(window, "ytInitialPlayerResponse", {
    configurable: true,
    get: () => firstVideo,
    set: value => { firstVideo = clean(value); }
  });

  // Without its ad, YouTube holds a video back for about as long as the ad would run:
  // it sends a few bytes that mean "wait". Asking for the video again skips that.
  let asks = 0, askedFor = "";
  const nothingLoaded = () => document.querySelector("#movie_player video")?.readyState === 0;

  const askAgain = () => {
    const player = document.getElementById("movie_player");
    const id = player?.getPlayerResponse?.()?.videoDetails?.videoId;
    if (!id || !nothingLoaded()) return;
    if (id !== askedFor) [askedFor, asks] = [id, 0];
    if (asks++ < maxAsks) player.loadVideoById(id, player.getCurrentTime());
  };

  const saysWait = async answer => {
    const reader = answer.body.getReader();
    const { value } = await reader.read();
    const isAll = value?.length < waitSize && (await reader.read()).done;
    reader.cancel();
    return isAll;
  };

  window.fetch = new Proxy(window.fetch, {
    apply: async (fetch, self, args) => {
      const answer = await Reflect.apply(fetch, self, args);
      if (answer.body && answer.url.includes("/videoplayback") && nothingLoaded()) {
        saysWait(answer.clone()).then(wait => { if (wait) askAgain(); }, () => {});
      }
      return answer;
    }
  });

  addEventListener("DOMContentLoaded", () => {
    const style = document.createElement("style");
    style.textContent = adBoxes.join(", ") + " { display: none !important; }";
    document.documentElement.append(style);
  });
})();
