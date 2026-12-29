// OpenVOD Official Plugin: Telegram / Feishu / DingTalk Webhook Notifier

function notifyAll(title, text) {
  var cfg = openvod.config() || {};
  var fullText = "[OpenVOD] " + title + "\n" + text;

  if (cfg.telegram_bot_token && cfg.telegram_chat_id) {
    openvod.http.post("https://api.telegram.org/bot" + cfg.telegram_bot_token + "/sendMessage", {
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ chat_id: String(cfg.telegram_chat_id), text: fullText })
    });
  }
  if (cfg.feishu_webhook) {
    openvod.http.post(String(cfg.feishu_webhook), {
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ msg_type: "text", content: { text: fullText } })
    });
  }
  if (cfg.dingtalk_webhook) {
    openvod.http.post(String(cfg.dingtalk_webhook), {
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ msgtype: "text", text: { content: fullText } })
    });
  }
  openvod.kv.set("last_alert", { title: title, text: text });
}

openvod.on("health.dead_link", function (payload) {
  var p = payload || {};
  notifyAll("片源死链告警", "剧集 #" + p.episode_id + " (" + (p.source_code || "") + ") 失效: " + (p.error || p.http_status));
  return payload;
});

openvod.on("order.paid", function (payload) {
  var p = payload || {};
  notifyAll("新订单收款成功", "单号: " + (p.order_no || "") + " 金额: ¥" + ((p.amount_cents || 0) / 100).toFixed(2) + " (" + (p.product_name || "") + ")");
  return payload;
});

openvod.on("transcode.completed", function (payload) {
  var p = payload || {};
  notifyAll("转码任务完成", "视频 #" + (p.video_id || "") + " 已生成自适应 HLS 切片");
  return payload;
});
