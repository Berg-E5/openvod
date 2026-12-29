// OpenVOD Official Plugin: TVBox / 影视仓 / MacCMS v10 Compatible VOD API
// Endpoint: GET /ext/tvbox-source/vod?ac=list|detail&t=<type_id>&pg=<page>&wd=<keyword>&ids=<id1,id2>&token=<optional>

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
