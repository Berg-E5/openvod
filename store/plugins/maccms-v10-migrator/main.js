// OpenVOD Official Plugin: MacCMS v10 Lossless Migrator
// Admin Routes:
//   POST /api/v1/admin/plugins/maccms-v10-migrator/call/run
//   GET  /api/v1/admin/plugins/maccms-v10-migrator/call/status

openvod.adminRoute("POST", "/run", function (req) {
  var body = req.body || {};
  var opts = {
    mysql_dsn: body.mysql_dsn || "",
    table_prefix: body.table_prefix || "mac_",
    snapshot_json: body.snapshot_json || "",
    dry_run: !!body.dry_run,
    migrate_users: !!body.migrate_users,
    limit: body.limit ? parseInt(body.limit, 10) : 0
  };

  openvod.log.info("starting MacCMS v10 migration (dry_run=" + opts.dry_run + ")");
  var report = openvod.migrator.importMacCMSv10(opts);
  if (report && report.error) {
    return {
      _status: 400,
      _body: { code: 40001, message: report.error }
    };
  }
  openvod.kv.set("last_report", report);
  return {
    code: 0,
    message: "ok",
    data: report
  };
});

openvod.adminRoute("GET", "/status", function () {
  return {
    code: 0,
    message: "ok",
    data: {
      last_report: openvod.kv.get("last_report")
    }
  };
});

openvod.log.info("MacCMS v10 migrator plugin ready");
