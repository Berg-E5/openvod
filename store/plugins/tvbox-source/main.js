// OpenVOD Official Plugin: TVBox / 影视仓 / MacCMS v10 Compatible VOD API & One-Click Config
// Config URL (paste directly into TVBox / 影视仓 "配置地址"): GET /ext/tvbox-source/config.json
// Single-Site VOD API (type=1): GET /ext/tvbox-source/vod?ac=list|detail&t=<type_id>&pg=<page>&wd=<keyword>&ids=<id1,id2>&token=<optional>

function checkToken(cfg, q) {
  if (cfg.access_token && String(cfg.access_token).length > 0) {
    if (String(q.token || "") !== String(cfg.access_token)) {
      return false;
    }
  }
  return true;
}

function renderTVBoxConfig(req) {
  var cfg = openvod.config() || {};
  var q = req.query || {};
  if (!checkToken(cfg, q)) {
    return {
      _status: 401,
      _body: { code: 401, msg: "invalid access token" }
    };
  }

  var baseUrl = String(cfg.base_url || req.base_url || "").replace(/\/+$/, "");
  var siteName = String(cfg.site_name || req.site_name || "OpenVOD 影院");
  var apiUrl = baseUrl + "/ext/tvbox-source/vod";
  if (cfg.access_token && String(cfg.access_token).length > 0) {
    apiUrl += "?token=" + encodeURIComponent(String(cfg.access_token));
  }

  var cats = openvod.catalog.categories() || [];
  var catNames = [];
  for (var i = 0; i < cats.length; i++) {
    if (cats[i] && cats[i].name) {
      catNames.push(String(cats[i].name));
    }
  }

  var siteEntry = {
    key: "openvod_main",
    name: siteName,
    type: 1,
    api: apiUrl,
    searchable: 1,
    quickSearch: 1,
    filterable: 1
  };
  if (catNames.length > 0) {
    siteEntry.categories = catNames;
  }

  return {
    spider: "",
    wallpaper: "",
    sites: [siteEntry],
    lives: [],
    parses: [],
    flags: ["m3u8", "hls", "mp4", "rym3u8", "jlm3u8", "ffm3u8", "lzm3u8", "wlm3u8", "bfzym3u8"],
    ijk: [
      {
        group: "软解码",
        options: [
          { category: 4, name: "opensles", value: "0" },
          { category: 4, name: "overlay-format", value: "842225234" },
          { category: 4, name: "framedrop", value: "1" },
          { category: 4, name: "soundtouch", value: "1" },
          { category: 4, name: "start-on-probesize", value: "1" },
          { category: 1, name: "http-detect-range-support", value: "0" },
          { category: 1, name: "fflags", value: "fastseek" },
          { category: 2, name: "skip_loop_filter", value: "48" },
          { category: 4, name: "reconnect", value: "1" },
          { category: 4, name: "max-buffer-size", value: "5242880" },
          { category: 4, name: "enable-accurate-seek", value: "0" },
          { category: 4, name: "mediacodec", value: "0" },
          { category: 4, name: "mediacodec-auto-rotate", value: "0" },
          { category: 4, name: "mediacodec-handle-resolution-change", value: "0" },
          { category: 4, name: "mediacodec-hevc", value: "0" },
          { category: 1, name: "dns_cache_timeout", value: "600000000" }
        ]
      },
      {
        group: "硬解码",
        options: [
          { category: 4, name: "opensles", value: "0" },
          { category: 4, name: "overlay-format", value: "842225234" },
          { category: 4, name: "framedrop", value: "1" },
          { category: 4, name: "soundtouch", value: "1" },
          { category: 4, name: "start-on-probesize", value: "1" },
          { category: 1, name: "http-detect-range-support", value: "0" },
          { category: 1, name: "fflags", value: "fastseek" },
          { category: 2, name: "skip_loop_filter", value: "48" },
          { category: 4, name: "reconnect", value: "1" },
          { category: 4, name: "max-buffer-size", value: "5242880" },
          { category: 4, name: "enable-accurate-seek", value: "0" },
          { category: 4, name: "mediacodec", value: "1" },
          { category: 4, name: "mediacodec-auto-rotate", value: "1" },
          { category: 4, name: "mediacodec-handle-resolution-change", value: "1" },
          { category: 4, name: "mediacodec-hevc", value: "1" },
          { category: 1, name: "dns_cache_timeout", value: "600000000" }
        ]
      }
    ]
  };
}

function renderTVBoxDepot(req) {
  var cfg = openvod.config() || {};
  var q = req.query || {};
  if (!checkToken(cfg, q)) {
    return {
      _status: 401,
      _body: { code: 401, msg: "invalid access token" }
    };
  }
  var baseUrl = String(cfg.base_url || req.base_url || "").replace(/\/+$/, "");
  var siteName = String(cfg.site_name || req.site_name || "OpenVOD 影院");
  var cfgUrl = baseUrl + "/ext/tvbox-source/config.json";
  if (cfg.access_token && String(cfg.access_token).length > 0) {
    cfgUrl += "?token=" + encodeURIComponent(String(cfg.access_token));
  }
  return {
    urls: [
      {
        url: cfgUrl,
        name: siteName
      }
    ]
  };
}

openvod.route("GET", "/config.json", renderTVBoxConfig);
openvod.route("GET", "/config", renderTVBoxConfig);
openvod.route("GET", "/depot.json", renderTVBoxDepot);
openvod.route("GET", "/depot", renderTVBoxDepot);

function buildPlayStrings(detail) {
  var lines = detail.play_lines || [];
  var fromArr = [];
  var urlArr = [];
  for (var i = 0; i < lines.length; i++) {
    var line = lines[i];
    var src = line.source || {};
    var eps = line.episodes || [];
    if (!eps.length) continue;
    fromArr.push(src.code || src.name || ("line" + (i + 1)));
    var epParts = [];
    for (var j = 0; j < eps.length; j++) {
      var ep = eps[j];
      if (!ep.play_url) continue;
      epParts.push((ep.title || ("第" + (j + 1) + "集")) + "$" + ep.play_url);
    }
    urlArr.push(epParts.join("#"));
  }
  return {
    vod_play_from: fromArr.join("$$$"),
    vod_play_url: urlArr.join("$$$")
  };
}

function toSummaryItem(v) {
  return {
    vod_id: v.id,
    vod_name: v.title || "",
    type_id: v.category_id || 0,
    type_name: v.category_name || "",
    vod_en: v.slug || "",
    vod_time: v.updated_at || "",
    vod_remarks: v.remarks || "",
    vod_pic: v.poster_url || "",
    vod_year: v.release_year ? String(v.release_year) : "",
    vod_area: v.region || "",
    vod_score: v.rating ? String(v.rating) : "0.0"
  };
}

function toDetailItem(detail) {
  var v = detail.video || {};
  var play = buildPlayStrings(detail);
  var item = toSummaryItem(v);
  item.vod_sub = v.sub_title || "";
  item.vod_lang = v.language || "";
  item.vod_director = (v.directors || []).join(",");
  item.vod_actor = (v.actors || []).join(",");
  item.vod_class = (v.genres || []).join(",");
  item.vod_content = v.synopsis || "";
  item.vod_douban_id = v.douban_id || 0;
  item.vod_play_from = play.vod_play_from;
  item.vod_play_url = play.vod_play_url;
  return item;
}

openvod.route("GET", "/vod", function (req) {
  var cfg = openvod.config() || {};
  var q = req.query || {};

  if (cfg.access_token && String(cfg.access_token).length > 0) {
    if (q.token !== String(cfg.access_token)) {
      return {
        _status: 401,
        _body: { code: 401, msg: "invalid access token" }
      };
    }
  }

  var ac = (q.ac || "list").toLowerCase();
  var pg = parseInt(q.pg || "1", 10);
  if (isNaN(pg) || pg < 1) pg = 1;
  var limit = parseInt(q.limit || cfg.page_size || "20", 10);
  if (isNaN(limit) || limit < 1 || limit > 50) limit = 20;

  var cats = openvod.catalog.categories() || [];
  var classList = [];
  for (var i = 0; i < cats.length; i++) {
    classList.push({
      type_id: cats[i].id,
      type_name: cats[i].name
    });
  }

  // Detail by explicit comma-separated IDs
  if (q.ids && String(q.ids).length > 0) {
    var parts = String(q.ids).split(",");
    var detailList = [];
    for (var k = 0; k < parts.length; k++) {
      var idNum = parseInt(parts[k], 10);
      if (!isNaN(idNum) && idNum > 0) {
        var det = openvod.catalog.getVideoDetail(idNum);
        if (det && det.video) {
          detailList.push(toDetailItem(det));
        }
      }
    }
    return {
      code: 1,
      msg: "数据列表",
      page: 1,
      pagecount: 1,
      limit: String(detailList.length),
      total: detailList.length,
      class: classList,
      list: detailList
    };
  }

  var queryOpts = { page: pg, page_size: limit };
  if (q.t) {
    var catID = parseInt(q.t, 10);
    if (!isNaN(catID) && catID > 0) queryOpts.category_id = catID;
  }
  if (q.wd) {
    queryOpts.keyword = String(q.wd);
  }

  var res = openvod.catalog.listVideos(queryOpts) || { items: [], total: 0, total_pages: 1 };
  var items = res.items || [];
  var outList = [];

  for (var m = 0; m < items.length; m++) {
    if (ac === "detail" || ac === "videolist") {
      var full = openvod.catalog.getVideoDetail(items[m].id);
      if (full && full.video) {
        outList.push(toDetailItem(full));
        continue;
      }
    }
    outList.push(toSummaryItem(items[m]));
  }

  return {
    code: 1,
    msg: "数据列表",
    page: pg,
    pagecount: res.total_pages || 1,
    limit: String(limit),
    total: res.total || outList.length,
    class: classList,
    list: outList
  };
});

openvod.log.info("TVBox source plugin loaded at /ext/tvbox-source/vod");
