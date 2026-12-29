// OpenVOD Goja JS Sandbox Plugin Example
openvod.on("play.before_resolve", function (ctx) {
  openvod.log.info("resolving episode=" + ctx.episode_id + " source=" + ctx.source_code);
  return ctx;
});

openvod.on("video.after_publish", function (ctx) {
  const cfg = openvod.config();
  if (!cfg.indexnow_key || !cfg.site_domain) {
    return;
  }
  const resp = openvod.http.post("https://api.indexnow.org/indexnow", {
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      host: cfg.site_domain,
      key: cfg.indexnow_key,
      urlList: ["https://" + cfg.site_domain + "/video/" + ctx.slug]
    })
  });
  openvod.log.info("indexnow push status=" + resp.status);
});
