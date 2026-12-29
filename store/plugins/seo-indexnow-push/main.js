// OpenVOD Official Plugin: IndexNow / Bing SEO Auto-Push

openvod.on("video.after_publish", function (payload) {
  var cfg = openvod.config() || {};
  if (!cfg.site_host || !cfg.indexnow_key || !payload || !payload.slug) {
    return payload;
  }
  var host = String(cfg.site_host).replace(/^https?:\/\//, "").replace(/\/$/, "");
  var targetUrl = "https://" + host + "/video/" + payload.slug;

  var body = JSON.stringify({
    host: host,
    key: String(cfg.indexnow_key),
    urlList: [targetUrl]
  });

  var resp = openvod.http.post("https://api.indexnow.org/indexnow", {
    headers: { "Content-Type": "application/json; charset=utf-8" },
    body: body
  });

  var count = openvod.kv.get("pushed_count") || 0;
  openvod.kv.set("pushed_count", count + 1);
  openvod.kv.set("last_url", targetUrl);
  openvod.log.info("IndexNow pushed " + targetUrl + " status=" + (resp ? resp.status : 0));
  return payload;
});
