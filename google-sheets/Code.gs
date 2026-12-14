// Автор: Чепурных Артур
// Script Properties: API_BASE, JWT

var PROPS = PropertiesService.getScriptProperties();

function onOpen() {
  SpreadsheetApp.getUi()
    .createMenu("Spendwise")
    .addItem("Save API settings", "promptSettings")
    .addItem("Login", "promptLogin")
    .addItem("Send selected transaction", "sendSelectedTransaction")
    .addItem("Send all new transactions", "sendAllTransactions")
    .addItem("Upsert selected budget", "sendSelectedBudget")
    .addItem("Load report", "loadReport")
    .addToUi();
}

function promptSettings() {
  var ui = SpreadsheetApp.getUi();
  var base = ui.prompt("API base URL (no trailing slash)").getResponseText();
  if (base) {
    PROPS.setProperty("API_BASE", base.replace(/\/$/, ""));
  }
}

function promptLogin() {
  var ui = SpreadsheetApp.getUi();
  var email = ui.prompt("Email").getResponseText();
  var password = ui.prompt("Password").getResponseText();
  var res = api_("POST", "/api/auth/login", { email: email, password: password }, false);
  PROPS.setProperty("JWT", res.access_token);
  ui.alert("Logged in as " + res.email);
}

function sendSelectedTransaction() {
  var row = SpreadsheetApp.getActiveSheet().getActiveCell().getRow();
  sendTransactionRow_(row);
}

function sendAllTransactions() {
  var sh = sheet_("Transactions");
  var values = sh.getDataRange().getValues();
  for (var i = 1; i < values.length; i++) {
    if (!values[i][0]) continue;
    sendTransactionRow_(i + 1);
  }
}

function sendTransactionRow_(row) {
  var sh = sheet_("Transactions");
  var amount = sh.getRange(row, 1).getValue();
  var category = sh.getRange(row, 2).getValue();
  var description = sh.getRange(row, 3).getValue();
  var date = formatDate_(sh.getRange(row, 4).getValue());
  var res = api_("POST", "/api/transactions", {
    amount: Number(amount),
    category: String(category),
    description: String(description || ""),
    date: date
  }, true);
  sh.getRange(row, 5).setValue(res.id);
}

function sendSelectedBudget() {
  var sh = sheet_("Budgets");
  var row = sh.getActiveCell().getRow();
  var category = sh.getRange(row, 1).getValue();
  var limit = sh.getRange(row, 2).getValue();
  var res = api_("POST", "/api/budgets", { category: String(category), limit: Number(limit) }, true);
  sh.getRange(row, 3).setValue(res.id);
}

function loadReport() {
  var ui = SpreadsheetApp.getUi();
  var from = ui.prompt("From (YYYY-MM-DD)").getResponseText();
  var to = ui.prompt("To (YYYY-MM-DD)").getResponseText();
  var res = api_("GET", "/api/reports/summary?from=" + encodeURIComponent(from) + "&to=" + encodeURIComponent(to), null, true);
  var sh = sheet_("Report");
  sh.clear();
  sh.getRange(1, 1, 1, 5).setValues([["from", "to", "total_spent", "cache_hit", ""]]);
  sh.getRange(2, 1, 1, 4).setValues([[res.from, res.to, res.total_spent, res.cache_hit]]);
  sh.getRange(4, 1, 1, 4).setValues([["category", "spent", "budget", "budget_used_percent"]]);
  var rows = (res.by_category || []).map(function (c) {
    return [c.category, c.spent, c.budget, c.budget_used_percent];
  });
  if (rows.length) {
    sh.getRange(5, 1, rows.length, 4).setValues(rows);
  }
}

function sheet_(name) {
  var ss = SpreadsheetApp.getActive();
  var sh = ss.getSheetByName(name);
  if (!sh) sh = ss.insertSheet(name);
  return sh;
}

function formatDate_(v) {
  if (Object.prototype.toString.call(v) === "[object Date]") {
    return Utilities.formatDate(v, Session.getScriptTimeZone(), "yyyy-MM-dd");
  }
  return String(v);
}

function api_(method, path, body, auth) {
  var base = PROPS.getProperty("API_BASE");
  if (!base) throw new Error("Set API_BASE via Spendwise → Save API settings");
  var headers = { "Content-Type": "application/json" };
  if (auth) {
    var jwt = PROPS.getProperty("JWT");
    if (!jwt) throw new Error("Login first");
    headers.Authorization = "Bearer " + jwt;
  }
  var options = { method: method, headers: headers, muteHttpExceptions: true };
  if (body && method !== "GET") options.payload = JSON.stringify(body);
  var resp = UrlFetchApp.fetch(base + path, options);
  var text = resp.getContentText();
  var code = resp.getResponseCode();
  if (code < 200 || code >= 300) {
    throw new Error("HTTP " + code + ": " + text);
  }
  return text ? JSON.parse(text) : {};
}
