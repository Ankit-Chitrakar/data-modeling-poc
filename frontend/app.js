"use strict";

/* ── API ──────────────────────────────────────────────────────── */
const DEFAULT_API = "http://localhost:8081/api/v1";
let API = localStorage.getItem("apiBase") || DEFAULT_API;

const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => [...r.querySelectorAll(s)];
const esc = (v) => String(v).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

async function api(method, path, body) {
  const res = await fetch(API + path, {
    method, headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  const json = text ? JSON.parse(text) : null;
  if (!res.ok) throw new Error((json && json.error && json.error.message) || `HTTP ${res.status}`);
  return json;
}
const get = (p) => api("GET", p);
const post = (p, b) => api("POST", p, b);
const del = (p) => api("DELETE", p);

async function uploadFile(path, file) {
  const fd = new FormData(); fd.append("file", file);
  const res = await fetch(API + path, { method: "POST", body: fd });
  const json = await res.json().catch(() => null);
  if (!res.ok) throw new Error((json && json.error && json.error.message) || `HTTP ${res.status}`);
  return json;
}

function toast(msg, kind = "ok") {
  const t = $("#toast"); t.textContent = msg; t.className = `toast show ${kind}`;
  setTimeout(() => (t.className = "toast"), 3400);
}

/* ── State ────────────────────────────────────────────────────── */
const S = {
  connections: [], attrIndex: {}, models: [], model: null,
  browse: { limit: 25, offset: 0 },
  outputs: new Set(), // "connId|schema.table" of materialized outputs — excluded from mappable sources
  canvasFilter: "",
  _modalFieldId: null,
};

// Build a fast lookup of materialized output objects so they never show as sources.
async function loadOutputs() {
  try {
    const list = (await get("/materialized-outputs")).data || [];
    S.outputs = new Set(list.map((o) => `${o.connection_id}|${o.schema}.${o.table}`));
  } catch { S.outputs = new Set(); }
}
// True if this asset (of a connection) is a materialization output, not a real source.
function isOutputAsset(connId, asset) {
  const schema = asset.schema_name || "public";
  return S.outputs.has(`${connId}|${schema}.${asset.name}`);
}
// Assets of a connection that are real, mappable sources (outputs excluded).
function mappableAssets(c) { return (c.assets || []).filter((a) => !isOutputAsset(c.id, a)); }

const connBadge = (t) => {
  const cls = t === "csv" ? "csv" : t === "bigquery" ? "bq" : "pg";
  return `<span class="badge badge-${cls}">${t === "bigquery" ? "BigQuery" : t}</span>`;
};

function ruleTags(rules, isPK) {
  const t = [];
  if (isPK) t.push(`<span class="tag tag-key">🔑 PK</span>`);
  const r = rules || {};
  if (r.not_null) t.push(`<span class="tag tag-rule">not_null</span>`);
  if (r.unique) t.push(`<span class="tag tag-rule">unique</span>`);
  if (r.regex) t.push(`<span class="tag tag-rule">regex</span>`);
  if (r.min != null) t.push(`<span class="tag tag-rule">min ${r.min}</span>`);
  if (r.max != null) t.push(`<span class="tag tag-rule">max ${r.max}</span>`);
  if (r.enum) t.push(`<span class="tag tag-rule">enum(${r.enum.length})</span>`);
  return t.join(" ") || '<span class="null">—</span>';
}

/* ── Step navigation ──────────────────────────────────────────── */
$$(".step").forEach((b) =>
  b.addEventListener("click", () => goStep(b.dataset.step))
);
function goStep(n) {
  $$(".step").forEach((s) => s.classList.toggle("active", s.dataset.step === n));
  $$(".panel").forEach((p) => p.classList.toggle("active", p.dataset.panel === n));
  if (n === "2") { renderBuild(); }
  if (n === "3") { refreshCatalog(); populateIdentity("#prevIdentity"); }
  if (n === "4") { populateTargets(); populateIdentity("#targetIdentity"); browse(true); loadSchedule(); }
  refreshStepState();
}
function refreshStepState() {
  const done = {
    1: S.connections.length > 0,
    2: !!S.model,   // model selected = step 2 entered; coverage bar shows mapping quality
    3: !!S._previewed,
    4: !!S._shipped,
  };
  $$(".step").forEach((s) => {
    const n = s.dataset.step;
    s.classList.toggle("done", !s.classList.contains("active") && !!done[n]);
  });
}

/* ── Health ───────────────────────────────────────────────────── */
$("#apiBase").value = API;
$("#apiBase").addEventListener("change", (e) => { API = e.target.value.trim().replace(/\/$/, ""); localStorage.setItem("apiBase", API); ping(); });
$("#pingBtn").addEventListener("click", ping);
async function ping() {
  try { const r = await fetch(API.replace(/\/api\/v1$/, "") + "/health"); $("#healthDot").className = "dot " + (r.ok ? "dot-on" : "dot-off"); }
  catch { $("#healthDot").className = "dot dot-off"; }
}

/* ── STEP 1: sources ──────────────────────────────────────────── */
$$(".seg-btn").forEach((b) => b.addEventListener("click", async () => {
  $$(".seg-btn").forEach((x) => x.classList.toggle("active", x === b));
  $$(".src-form").forEach((f) => (f.hidden = f.dataset.form !== b.dataset.src));
  if (b.dataset.src === "bq") await checkBqConfig();
}));

async function checkBqConfig() {
  try {
    const r = await get("/oauth/bigquery/config");
    const notice = $("#bqUnconfigured");
    const btn = $("#addBqBtn");
    if (!r.configured) {
      notice.hidden = false;
      btn.disabled = true;
    } else {
      notice.hidden = true;
      btn.disabled = false;
    }
  } catch { /* server may be down — leave form enabled, will error on submit */ }
}

$("#addPgBtn").addEventListener("click", async () => {
  const name = $("#pgName").value.trim(), url = $("#pgUrl").value.trim();
  if (!name || !url) return toast("name and URL required", "err");
  try {
    const c = (await post("/connections", { name, connector_type: "postgres", config: { url } })).data;
    await post(`/connections/${c.id}/test`, {});
    const s = (await post(`/connections/${c.id}/sync`, {})).data;
    toast(`Connected — ${s.tables_synced} tables, ${s.attributes_synced} columns`);
    $("#pgName").value = ""; $("#pgUrl").value = "";
    await loadConnections();
  } catch (e) { toast(e.message, "err"); }
});

const dz = $("#dropzone");
dz.addEventListener("click", () => $("#csvFile").click());
$("#csvFile").addEventListener("change", () => { if ($("#csvFile").files[0]) $("#dropText").textContent = $("#csvFile").files[0].name; });
["dragover", "dragleave", "drop"].forEach((ev) => dz.addEventListener(ev, (e) => {
  e.preventDefault(); dz.classList.toggle("drag", ev === "dragover");
  if (ev === "drop" && e.dataTransfer.files[0]) { $("#csvFile").files = e.dataTransfer.files; $("#dropText").textContent = e.dataTransfer.files[0].name; }
}));
$("#addCsvBtn").addEventListener("click", async () => {
  const name = $("#csvName").value.trim(), file = $("#csvFile").files[0];
  if (!name || !file) return toast("name and file required", "err");
  try {
    let conn = S.connections.find((c) => c.connector_type === "csv" && c.name === name);
    // empty config → backend gives this CSV connection its own isolated folder
    if (!conn) conn = (await post("/connections", { name, connector_type: "csv", config: {} })).data;
    const s = (await uploadFile(`/connections/${conn.id}/upload`, file)).data;
    toast(`Uploaded ${file.name} — ${s.tables_synced} CSV tables visible`);
    $("#csvName").value = ""; $("#csvFile").value = ""; $("#dropText").textContent = "Click or drag a .csv here";
    await loadConnections();
  } catch (e) { toast(e.message, "err"); }
});
/* BigQuery: redirect browser to Google consent screen. The backend handles the
   code exchange and creates the connection; it then redirects back here with
   ?bq_connected=<id> or ?bq_error=<msg> which init() picks up on page load. */
$("#addBqBtn").addEventListener("click", () => {
  const name = $("#bqName").value.trim();
  const project = $("#bqProject").value.trim();
  if (!name || !project) return toast("connection name and GCP project ID are required", "err");
  const base = API.replace(/\/api\/v1$/, "");
  window.location.href = `${base}/api/v1/oauth/bigquery/start?name=${encodeURIComponent(name)}&project=${encodeURIComponent(project)}`;
});

// Refresh = re-discover every connection against its live DB (slower, but the
// counts/tables always reflect reality), then reload.
async function resyncAll() {
  const btn = $("#refreshConns");
  const label = btn.textContent;
  btn.disabled = true; btn.textContent = "Syncing…";
  try {
    const list = (await get("/connections")).data || [];
    await Promise.all(list.map((c) => post(`/connections/${c.id}/sync`, {}).catch(() => {})));
    await loadConnections();
    toast("sources re-synced");
  } catch (e) { toast(e.message, "err"); }
  finally { btn.disabled = false; btn.textContent = label; }
}
$("#refreshConns").addEventListener("click", resyncAll);

async function loadConnections() {
  const list = (await get("/connections")).data || [];
  S.attrIndex = {}; S.connections = [];
  for (const c of list) {
    const assets = (await get(`/connections/${c.id}/assets`)).data || [];
    for (const a of assets) {
      a.attrs = (await get(`/connection-assets/${a.id}/attributes`)).data || [];
      for (const at of a.attrs) S.attrIndex[at.id] = { col: at.name, asset: a.name, connector: c.connector_type, connName: c.name };
    }
    c.assets = assets; S.connections.push(c);
  }
  renderConnList(); populateTargets(); refreshStepState();
  if ($("#srcPalette")) renderPalette(); // keep the Build palette in sync after (re)sync
}

function renderConnList() {
  $("#connCount").textContent = S.connections.length;
  const el = $("#connList");
  if (!S.connections.length) { el.innerHTML = `<p class="empty">No sources yet — add one above.</p>`; return; }
  el.innerHTML = S.connections.map((c, i) => {
    const cols = (c.assets || []).reduce((n, a) => n + (a.attrs || []).length, 0);
    // group assets by schema
    const groups = {};
    (c.assets || []).forEach((a) => { (groups[a.schema_name || ""] = groups[a.schema_name || ""] || []).push(a); });
    const body = Object.entries(groups).map(([schema, assets]) => `
      <div class="schema-grp">
        ${schema ? `<h4>${esc(schema)}</h4>` : ""}
        ${assets.map((a) => `<div class="asset"><b>${esc(a.name)}</b> <span class="cols">${(a.attrs || []).map((x) => x.name).join(", ")}</span></div>`).join("")}
      </div>`).join("");
    return `<div class="conn-item" data-ci="${i}">
      <div class="conn-row" data-toggle="${i}">
        <span class="conn-name"><span class="chevron">▸</span>${esc(c.name)} ${connBadge(c.connector_type)}</span>
        <span class="conn-meta">
          <span class="conn-sub">${(c.assets || []).length} tables · ${cols} columns</span>
          <button class="btn btn-danger conn-del" data-del="${c.id}" title="Remove this connection">✕</button>
        </span>
      </div>
      <div class="conn-body">${body || '<p class="empty">no tables</p>'}</div>
    </div>`;
  }).join("");
  $$("[data-toggle]").forEach((r) => r.addEventListener("click", () => r.parentElement.classList.toggle("open")));
  $$(".conn-del").forEach((b) => b.addEventListener("click", async (e) => {
    e.stopPropagation();
    if (!confirm("Remove this connection?")) return;
    try { await del(`/connections/${b.dataset.del}`); toast("source removed"); await loadConnections(); }
    catch (err) { toast(err.message, "err"); }
  }));
}

/* ══ STEP 2: BUILD — sources palette + drag-drop model canvas + relations ══ */

$("#createModelBtn").addEventListener("click", async () => {
  const name = $("#modelName").value.trim();
  if (!name) return toast("type a model name first", "err");
  try {
    const m = (await post("/models", { name, description: $("#modelDesc").value.trim() || undefined })).data;
    toast(`model "${m.name}" created`);
    $("#modelName").value = ""; $("#modelDesc").value = "";
    await loadModels(); await selectModel(m.id);
  } catch (e) { toast(e.message, "err"); }
});
$("#modelPicker").addEventListener("change", (e) => selectModel(e.target.value));

async function loadModels() {
  S.models = (await get("/models")).data || [];
  $("#modelPicker").innerHTML = `<option value="">— select a model —</option>` +
    S.models.map((m) => `<option value="${m.id}">${esc(m.name)}</option>`).join("");
  if (S.model) $("#modelPicker").value = S.model.id;
}
async function selectModel(id) {
  if (!id) { S.model = null; $("#buildModelName").textContent = ""; await renderCanvas(); return; }
  const m = S.models.find((x) => x.id === id);
  S.model = { id, name: m.name, fields: [] };
  $("#modelPicker").value = id;
  $("#buildModelName").textContent = m.name;
  if (!$("#targetTable").value) $("#targetTable").value = m.name.toLowerCase().replace(/[^a-z0-9_]/g, "_");
  await renderCanvas(); refreshStepState();
}

// Entry point when the Build tab opens.
async function renderBuild() {
  await loadModels(); await loadOutputs();
  renderPalette();
  await renderRelationships();
  await renderCanvas();
}

function inferType(dt) {
  const t = (dt || "").toLowerCase();
  if (/int|numeric|decimal|real|double|float|serial|money/.test(t)) return "number";
  if (/bool/.test(t)) return "boolean";
  if (/date|time/.test(t)) return "date";
  return "string";
}

/* ── Sources palette (draggable columns) ───────────────────────── */
function renderPalette() {
  const sources = S.connections.filter((c) => mappableAssets(c).length > 0);
  $("#srcCount").textContent = sources.reduce((n, c) => n + mappableAssets(c).length, 0);
  const q = (S.srcFilter || "").toLowerCase();
  if (!sources.length) { $("#srcPalette").innerHTML = `<p class="empty">Connect a source in step 1.</p>`; return; }
  $("#srcPalette").innerHTML = sources.map((c) => {
    const tables = mappableAssets(c).map((a) => {
      const cols = (a.attrs || []).filter((at) => !q || at.name.toLowerCase().includes(q) || a.name.toLowerCase().includes(q));
      if (!cols.length) return "";
      const colHtml = cols.map((at) => `
        <div class="src-col" draggable="true"
          data-conn="${c.id}" data-attr="${at.id}" data-col="${esc(at.name)}"
          data-table="${esc(a.name)}" data-schema="${esc(a.schema_name || "")}" data-dt="${esc(at.data_type || "")}">
          <span class="grip">⠿</span><span class="cn">${esc(at.name)}</span><span class="src-dt">${esc(at.data_type || "")}</span>
        </div>`).join("");
      return `<div class="src-table"><div class="src-tname">${esc(a.schema_name ? a.schema_name + "." : "")}${esc(a.name)} ${connBadge(c.connector_type)}</div>${colHtml}</div>`;
    }).join("");
    return tables ? `<div class="src-conn"><div class="src-cname">${esc(c.name)}</div>${tables}</div>` : "";
  }).join("") || `<p class="empty">No columns match.</p>`;

  $$(".src-col").forEach((el) => el.addEventListener("dragstart", (e) => {
    e.dataTransfer.setData("text/plain", JSON.stringify({ ...el.dataset }));
    e.dataTransfer.effectAllowed = "copy";
  }));
}
$("#srcSearch").addEventListener("input", (e) => { S.srcFilter = e.target.value; renderPalette(); });

/* ── Model canvas (field cards) ─────────────────────────────────── */
async function loadFields() {
  if (!S.model) return;
  S.model.fields = (await get(`/models/${S.model.id}/fields`)).data || [];
  $("#fieldCount") && ($("#fieldCount").textContent = S.model.fields.length);
}

// renderCanvas: full reload from API (call after data mutations)
async function renderCanvas() {
  const grid = $("#fieldsGrid");
  if (!S.model) {
    grid.innerHTML = `<p class="empty">Pick or create a model above, then drag columns in.</p>`;
    $("#dropHint").hidden = true; setCoverage(0, 0); return;
  }
  await loadFields();
  $("#dropHint").hidden = S.model.fields.length > 0;
  let mapped = 0;
  await Promise.all(S.model.fields.map(async (f) => {
    const maps = (await get(`/model-fields/${f.id}/mappings`)).data || [];
    if (maps.length) mapped++;
    f._maps = maps;
  }));
  setCoverage(mapped, S.model.fields.length);
  renderFieldCards();
  refreshStepState();
}

// renderFieldCards: pure HTML render from S.model.fields (no API calls)
function renderFieldCards() {
  if (!S.model) return;
  const grid = $("#fieldsGrid");
  const q = (S.canvasFilter || "").toLowerCase();
  const visible = q ? S.model.fields.filter((f) => f.name.toLowerCase().includes(q)) : S.model.fields;

  if (!visible.length) {
    grid.innerHTML = q
      ? `<p class="empty">No fields match "<b>${esc(q)}</b>".</p>`
      : ``;
    return;
  }

  grid.innerHTML = visible.map((f) => {
    const maps = f._maps || [];
    const chips = maps.map((mm) => {
      const info = S.attrIndex[mm.attribute_id];
      const cls = info && info.connector === "csv" ? "csv" : info && info.connector === "bigquery" ? "bq" : "pg";
      const label = info ? `${esc(info.asset)}.${esc(info.col)}` : "?";
      return `<span class="chip ${cls}"><b>${label}</b><span class="x" data-unmap="${mm.id}">✕</span></span>`;
    }).join("");
    const r = f.rules || {};
    const hasTags = f.is_identity_key || r.not_null || r.unique || r.regex || r.min != null || r.max != null || (r.enum && r.enum.length);
    return `<div class="bfield ${maps.length ? "mapped" : "unmapped"}" data-field="${f.id}">
      <div class="bfield-top">
        <span class="pk-badge ${f.is_identity_key ? "on" : ""}" title="${f.is_identity_key ? "Primary key" : "Not primary key"}">🔑</span>
        <span class="bfield-fname">${esc(f.name)}</span>
        <span class="bfield-ftype">${esc(f.data_type)}</span>
        <div class="bfield-actions">
          <button class="btn-icon bfield-edit" data-edit="${f.id}" title="Edit field">✎</button>
          <button class="btn-icon btn-danger" data-delf="${f.id}" title="Delete field">✕</button>
        </div>
      </div>
      <div class="bfield-chips">${chips || `<span class="no-map">Drop source column here</span>`}</div>
      ${hasTags ? `<div class="bfield-tags">${ruleTags(f.rules, f.is_identity_key)}</div>` : ""}
    </div>`;
  }).join("");

  wireCanvas();
}

function setCoverage(mapped, total) {
  $("#covText").textContent = `${mapped} / ${total} mapped`;
  $("#covFill").style.width = total ? `${(mapped / total) * 100}%` : "0";
}

function wireCanvas() {
  $$("[data-edit]").forEach((b) => b.addEventListener("click", () => openFieldModal(b.dataset.edit)));
  $$("[data-delf]").forEach((b) => b.addEventListener("click", async () => {
    if (!confirm("Delete this field?")) return;
    try { await del(`/model-fields/${b.dataset.delf}`); toast("field removed"); await renderCanvas(); }
    catch (e) { toast(e.message, "err"); }
  }));
  $$("[data-unmap]").forEach((x) => x.addEventListener("click", async () => {
    try { await del(`/field-attribute-mappings/${x.dataset.unmap}`); await renderCanvas(); }
    catch (e) { toast(e.message, "err"); }
  }));
  $$(".bfield").forEach((card) => {
    card.addEventListener("dragover", (e) => { e.preventDefault(); card.classList.add("drag"); });
    card.addEventListener("dragleave", () => card.classList.remove("drag"));
    card.addEventListener("drop", (e) => {
      e.preventDefault(); e.stopPropagation(); card.classList.remove("drag");
      onDropColumn(readDrag(e), card.dataset.field);
    });
  });
}

/* ── Canvas search ──────────────────────────────────────────────── */
$("#canvasSearch").addEventListener("input", (e) => {
  S.canvasFilter = e.target.value;
  renderFieldCards();
});

/* ── Field edit modal ────────────────────────────────────────────── */
function openFieldModal(fieldId) {
  const f = S.model && S.model.fields.find((x) => x.id === fieldId);
  if (!f) return;
  S._modalFieldId = fieldId;
  const r = f.rules || {};
  $("#modalName").value = f.name;
  $("#modalType").value = f.data_type;
  _setModalPK(f.is_identity_key);
  $("#modalNN").checked = !!r.not_null;
  $("#modalUQ").checked = !!r.unique;
  $("#modalRx").value = r.regex || "";
  $("#modalMin").value = r.min != null ? r.min : "";
  $("#modalMax").value = r.max != null ? r.max : "";
  $("#modalEnum").value = r.enum ? r.enum.join(", ") : "";
  _renderModalChips(f._maps || []);
  const el = $("#fieldModal");
  el.hidden = false;
  requestAnimationFrame(() => el.classList.add("open"));
  $("#modalName").select();
}

function closeFieldModal() {
  const el = $("#fieldModal");
  el.classList.remove("open");
  setTimeout(() => { el.hidden = true; S._modalFieldId = null; }, 220);
}

function _setModalPK(on) {
  if (on) { $("#modalPK").classList.add("on"); $("#modalPKLabel").textContent = "Primary key"; }
  else     { $("#modalPK").classList.remove("on"); $("#modalPKLabel").textContent = "Set as primary key"; }
}

function _renderModalChips(maps) {
  const el = $("#modalChips");
  if (!maps.length) {
    el.innerHTML = `<span class="no-map">No source mappings — drag a column onto the card</span>`;
    return;
  }
  el.innerHTML = maps.map((mm) => {
    const info = S.attrIndex[mm.attribute_id];
    const cls = info && info.connector === "csv" ? "csv" : info && info.connector === "bigquery" ? "bq" : "pg";
    const label = info ? `${esc(info.asset)}.${esc(info.col)}` : "?";
    return `<span class="chip ${cls}"><b>${label}</b><span class="x" data-modal-unmap="${mm.id}">✕</span></span>`;
  }).join("");
  $$("[data-modal-unmap]").forEach((x) => x.addEventListener("click", async () => {
    try {
      await del(`/field-attribute-mappings/${x.dataset.modalUnmap}`);
      const fresh = (await get(`/model-fields/${S._modalFieldId}/mappings`)).data || [];
      const f = S.model && S.model.fields.find((fx) => fx.id === S._modalFieldId);
      if (f) f._maps = fresh;
      _renderModalChips(fresh);
      renderFieldCards();
    } catch (e) { toast(e.message, "err"); }
  }));
}

// Wire modal events once
$("#modalClose").addEventListener("click", closeFieldModal);
$("#modalCancel").addEventListener("click", closeFieldModal);
$("#fieldModal").addEventListener("click", (e) => { if (e.target === e.currentTarget) closeFieldModal(); });
document.addEventListener("keydown", (e) => { if (e.key === "Escape" && !$("#fieldModal").hidden) closeFieldModal(); });

$("#modalPK").addEventListener("click", () => _setModalPK(!$("#modalPK").classList.contains("on")));

$("#modalSave").addEventListener("click", async () => {
  if (!S._modalFieldId) return;
  const f = S.model && S.model.fields.find((x) => x.id === S._modalFieldId);
  if (!f) return;
  const name = $("#modalName").value.trim();
  if (!name) return toast("field name is required", "err");
  const rules = {};
  if ($("#modalNN").checked) rules.not_null = true;
  if ($("#modalUQ").checked) rules.unique = true;
  const rx = $("#modalRx").value.trim(); if (rx) rules.regex = rx;
  const mn = $("#modalMin").value; if (mn !== "") rules.min = Number(mn);
  const mx = $("#modalMax").value; if (mx !== "") rules.max = Number(mx);
  const en = $("#modalEnum").value.trim();
  if (en) rules.enum = en.split(",").map((s) => s.trim()).filter(Boolean);
  const isIdentityKey = $("#modalPK").classList.contains("on");
  try {
    await api("PUT", `/model-fields/${S._modalFieldId}`, {
      name, data_type: $("#modalType").value,
      is_identity_key: isIdentityKey, is_required: !!rules.not_null, rules,
    });
    toast("field saved");
    closeFieldModal();
    await renderCanvas();
  } catch (e) { toast(e.message, "err"); }
});


/* ── Drag & drop onto the canvas ────────────────────────────────── */
function readDrag(e) { try { return JSON.parse(e.dataTransfer.getData("text/plain")); } catch { return null; } }

const canvasEl = $("#modelCanvas");
canvasEl.addEventListener("dragover", (e) => { e.preventDefault(); canvasEl.classList.add("drag"); });
canvasEl.addEventListener("dragleave", (e) => { if (e.target === canvasEl) canvasEl.classList.remove("drag"); });
canvasEl.addEventListener("drop", (e) => {
  e.preventDefault(); canvasEl.classList.remove("drag");
  if (e.target.closest(".bfield")) return; // handled by the card
  onDropColumn(readDrag(e), null);
});

// Drop a column: add to an existing field, or create one. Reuse a same-named
// field (natural identity fan-out), then auto-anchor / prompt a join.
async function onDropColumn(p, targetFieldId) {
  if (!p || !p.attr) return;
  if (!S.model) return toast("pick or create a model first", "err");
  try {
    let fieldId = targetFieldId;
    if (!fieldId) {
      const existing = S.model.fields.find((f) => f.name.toLowerCase() === p.col.toLowerCase());
      if (existing) fieldId = existing.id;
      else fieldId = (await post(`/models/${S.model.id}/fields`, { name: p.col, data_type: inferType(p.dt), rules: {} })).data.id;
    }
    await addMapping(fieldId, p.attr);
    await loadFields();
    await ensureAnchored(p);
    await renderCanvas();
  } catch (e) { toast(e.message, "err"); }
}

async function addMapping(fieldId, attrId) {
  try { await post("/field-attribute-mappings", { field_id: fieldId, attribute_id: attrId }); }
  catch (e) { if (!/exists|duplicate|409/i.test(e.message)) throw e; } // already mapped → fine
}

// Make the dropped column's table reachable from the identity: if the table has
// the identity column, auto-map identity to it (fan-out); else, if no join
// touches it, open the relations panel pre-aimed at that table.
async function ensureAnchored(p) {
  const idf = S.model.fields.find((f) => f.is_identity_key);
  if (!idf) return; // no PK yet → nothing to anchor against
  const conn = S.connections.find((c) => c.id === p.conn); if (!conn) return;
  const asset = (conn.assets || []).find((a) => (a.attrs || []).some((x) => x.id === p.attr)); // table holding the dropped column
  if (!asset) return;

  // column names the identity is (or would be) keyed on
  const idMaps = (await get(`/model-fields/${idf.id}/mappings`)).data || [];
  const idCols = idMaps.map((mm) => S.attrIndex[mm.attribute_id]).filter(Boolean).map((i) => i.col);
  if (!idCols.length) idCols.push(idf.name);
  const idAttr = (asset.attrs || []).find((a) => idCols.includes(a.name));

  if (idAttr) {
    // table has the identity column → auto fan-out the PK to it (no manual mapping)
    if (!idMaps.some((mm) => mm.attribute_id === idAttr.id)) await addMapping(idf.id, idAttr.id);
    return;
  }
  // table lacks the identity column — needs a join. Prompt unless one already touches it.
  if (conn.connector_type !== "postgres") return; // joins are postgres-only
  let rels = [];
  try { rels = (await get(`/connections/${conn.id}/relationships`)).data || []; } catch {}
  const touched = rels.some((r) => r.from_table === asset.name || r.to_table === asset.name);
  if (!touched) openRelPrompt(conn, asset);
}

function openRelPrompt(conn, asset) {
  $("#relConn").value = conn.id;
  fillRelAssets();
  $("#relToAsset").value = asset.id; fillRelCols("to");
  const prompt = $("#relPrompt");
  prompt.hidden = false;
  prompt.innerHTML = `⚠ <b>${esc(asset.name)}</b> isn't linked to your primary key yet. Define a join from a table that has it (e.g. the bridge table) <b>to ${esc(asset.name)}</b>, so its columns can be assembled onto each row.`;
  $("#relCard").classList.add("open");
  $("#relCard").scrollIntoView({ behavior: "smooth", block: "start" });
}
// collapse / expand the relations panel
$("#relToggle").addEventListener("click", () => $("#relCard").classList.toggle("open"));
$("#relToggle").addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); $("#relCard").classList.toggle("open"); } });

/* ── Relationships (joins) ──────────────────────────────────────── */
function pgConnsWithTables() { return S.connections.filter((c) => c.connector_type === "postgres" && mappableAssets(c).length); }
function fillRelAssets() {
  const c = S.connections.find((x) => x.id === $("#relConn").value);
  const opts = `<option value="" disabled selected>Select table…</option>` +
    (c ? mappableAssets(c) : []).map((a) => `<option value="${a.id}">${esc(a.schema_name ? a.schema_name + "." : "")}${esc(a.name)}</option>`).join("");
  $("#relFromAsset").innerHTML = opts; $("#relToAsset").innerHTML = opts;
  fillRelCols("from"); fillRelCols("to");
}
function fillRelCols(side) {
  const c = S.connections.find((x) => x.id === $("#relConn").value);
  const a = ((c && c.assets) || []).find((x) => x.id === $(side === "from" ? "#relFromAsset" : "#relToAsset").value);
  $(side === "from" ? "#relFromCol" : "#relToCol").innerHTML = `<option value="" disabled selected>Select column…</option>` +
    ((a && a.attrs) || []).map((x) => `<option value="${esc(x.name)}">${esc(x.name)}</option>`).join("");
}
async function renderRelationships() {
  const conns = pgConnsWithTables();
  $("#relConn").innerHTML = conns.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("") || `<option value="">connect a postgres source first</option>`;
  fillRelAssets();
  await listRelationships();
}
async function listRelationships() {
  const id = $("#relConn").value;
  if (!id) { $("#relList").innerHTML = ""; $("#relCount").textContent = "0"; return; }
  const rels = (await get(`/connections/${id}/relationships`)).data || [];
  $("#relCount").textContent = rels.length;
  if (rels.length) $("#relCard").classList.add("open"); // surface existing joins
  $("#relList").innerHTML = rels.map((r) =>
    `<div class="rel-item">
      <div class="rel-flow">
        <span class="rel-node from"><span class="rel-tbl">${esc(r.from_table)}</span><span class="rel-col">.${esc(r.from_column)}</span></span>
        <span class="rel-conn">→</span>
        <span class="rel-node to"><span class="rel-tbl">${esc(r.to_table)}</span><span class="rel-col">.${esc(r.to_column)}</span></span>
      </div>
      <button class="btn-icon btn-danger" data-relx="${r.id}" title="Remove link">✕</button>
    </div>`).join("") ||
    `<p class="empty">No joins defined yet — link two related tables above.</p>`;
  $$("[data-relx]").forEach((b) => b.addEventListener("click", async () => {
    try { await del(`/asset-relationships/${b.dataset.relx}`); toast("link removed"); await listRelationships(); }
    catch (e) { toast(e.message, "err"); }
  }));
}
$("#relConn").addEventListener("change", () => { fillRelAssets(); listRelationships(); });
$("#relFromAsset").addEventListener("change", () => fillRelCols("from"));
$("#relToAsset").addEventListener("change", () => fillRelCols("to"));
$("#addRelBtn").addEventListener("click", async () => {
  const body = {
    connection_id: $("#relConn").value, from_asset_id: $("#relFromAsset").value,
    from_column: $("#relFromCol").value, to_asset_id: $("#relToAsset").value, to_column: $("#relToCol").value,
  };
  if (!body.connection_id || !body.from_asset_id || !body.to_asset_id || !body.from_column || !body.to_column) return toast("pick tables and columns", "err");
  try {
    await post("/asset-relationships", body);
    toast("tables linked");
    $("#relPrompt").hidden = true;           // clear the auto-join nudge
    fillRelAssets();                          // reset From/To placeholders
    await listRelationships();
    if (S.model) await renderCanvas();        // the linked table's columns now assemble
  } catch (e) { toast(e.message, "err"); }
});

/* ── STEP 3: catalog + preview ────────────────────────────────── */
async function refreshCatalog() {
  if (!S.model) return;
  const cat = (await get(`/models/${S.model.id}/catalog`)).data || [];
  $("#catalogTable tbody").innerHTML = cat.map((v) => `<tr>
    <td><b>${esc(v.field_name)}</b></td>
    <td>${v.field_data_type}</td>
    <td>${v.is_identity_key ? "🔑" : ""}</td>
    <td>${ruleTags(v.rules, v.is_identity_key)}</td>
    <td class="mono">${esc(v.attribute_name)}</td>
    <td>${esc(v.asset_name)} ${connBadge(v.connector_type)}</td>
  </tr>`).join("") || `<tr><td colspan="6" class="empty">No mappings yet — map fields in step 3.</td></tr>`;
}
$("#refreshCatalog").addEventListener("click", refreshCatalog);

function populateIdentity(sel) {
  if (!S.model) return;
  const keys = S.model.fields.filter((f) => f.is_identity_key);
  const list = keys.length ? keys : S.model.fields;
  $(sel).innerHTML = list.map((f) => `<option value="${f.name}">${esc(f.name)}${f.is_identity_key ? " 🔑" : ""}</option>`).join("");
}

$("#previewBtn").addEventListener("click", async () => {
  if (!S.model) return toast("select a model", "err");
  await loadFields(); populateIdentity("#prevIdentity");
  try {
    const r = (await post(`/models/${S.model.id}/preview`, { identity_key: $("#prevIdentity").value, limit: Number($("#prevLimit").value) || 100 })).data;
    S._previewed = true; renderPreview(r); refreshStepState();
    toast(`previewed ${r.row_count} rows · ${r.violation_count} issues`);
  } catch (e) { toast(e.message, "err"); }
});
function renderPreview(r) {
  $("#previewSummary").innerHTML = `
    <div class="stat info"><div class="n">${r.row_count}</div><div class="l">merged rows</div></div>
    <div class="stat ok"><div class="n">${r.valid_rows}</div><div class="l">valid</div></div>
    <div class="stat ${r.violation_count ? "bad" : "ok"}"><div class="n">${r.violation_count}</div><div class="l">issues</div></div>
    <div class="stat"><div class="n">${r.sources_merged}</div><div class="l">sources merged</div></div>`;
  $("#previewTabs").hidden = false;
  const badge = $("#issuesBadge"); badge.textContent = r.violation_count; badge.classList.toggle("zero", r.violation_count === 0);

  const cols = r.columns || [];
  $("#previewTable").innerHTML = `<thead><tr>${cols.map((c) => `<th>${esc(c)}</th>`).join("")}</tr></thead><tbody>` +
    (r.rows || []).map((row) => `<tr>${cols.map((c) => row[c] == null ? '<td class="null">null</td>' : `<td>${esc(row[c])}</td>`).join("")}</tr>`).join("") + `</tbody>`;

  $("#violationsTable tbody").innerHTML = (r.violations || []).map((v) => `<tr>
    <td>${v.row_index}</td><td>${esc(v.identity)}</td><td>${esc(v.field)}</td>
    <td><span class="tag tag-rule">${v.rule}</span></td>
    <td>${v.value == null ? '<span class="null">null</span>' : esc(v.value)}</td>
    <td class="null">${esc(v.message)}</td></tr>`).join("") || `<tr><td colspan="6" class="empty">No issues 🎉</td></tr>`;
}
$$(".tab").forEach((t) => t.addEventListener("click", () => {
  $$(".tab").forEach((x) => x.classList.toggle("active", x === t));
  $("#dataPane").hidden = t.dataset.tab !== "data";
  $("#issuesPane").hidden = t.dataset.tab !== "issues";
}));

/* ── STEP 5: ship + browse ────────────────────────────────────── */
function populateTargets() {
  const pg = S.connections.filter((c) => c.connector_type === "postgres");
  $("#targetConn").innerHTML = pg.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("") +
    `<option value="__new__">➕ Add new target database…</option>`;
  toggleNewTarget();
}
$("#targetConn").addEventListener("change", toggleNewTarget);
function toggleNewTarget() { $("#newTargetForm").hidden = $("#targetConn").value !== "__new__"; }

$("#createTargetBtn").addEventListener("click", async () => {
  const name = $("#newTargetName").value.trim(), url = $("#newTargetUrl").value.trim();
  if (!name || !url) return toast("name and URL required", "err");
  try {
    const c = (await post("/connections", { name, connector_type: "postgres", config: { url } })).data;
    await post(`/connections/${c.id}/test`, {});
    await loadConnections(); populateTargets(); $("#targetConn").value = c.id; toggleNewTarget();
    $("#newTargetName").value = ""; $("#newTargetUrl").value = "";
    toast(`target "${name}" added`);
  } catch (e) { toast(e.message, "err"); }
});

$("#materializeBtn").addEventListener("click", async () => {
  if (!S.model) return toast("select a model", "err");
  const tc = $("#targetConn").value;
  if (tc === "__new__" || !tc) return toast("pick or add a target database", "err");
  const body = {
    target_connection_id: tc, target_schema: $("#targetSchema").value.trim() || "public",
    target_table: $("#targetTable").value.trim(), identity_key: $("#targetIdentity").value,
    materialized_as: $$('input[name="matAs"]').find((r) => r.checked).value,
  };
  if (!body.target_table) return toast("object name required", "err");
  try {
    const r = (await post(`/models/${S.model.id}/materialize`, body)).data;
    $("#matResult").innerHTML = `
      <div class="stat ok"><div class="n">${r.rows_upserted}</div><div class="l">rows written</div></div>
      <div class="stat ${r.rows_rejected ? "bad" : ""}"><div class="n">${r.rows_rejected || 0}</div><div class="l">rejected (invalid)</div></div>
      <div class="stat info"><div class="n">${r.materialized_as}</div><div class="l">object type</div></div>
      <div class="stat"><div class="n">${r.tables_merged}</div><div class="l">sources merged</div></div>`;
    if (r.rows_rejected) toast(`${r.rows_rejected} invalid rows dropped — see Preview (step 5) for details`, "ok");
    toast(`materialized ${r.materialized_as} → ${r.target_schema}.${r.target_table}`);
    S._shipped = true;
    // Re-discover the target so the freshly written table/view show in its
    // "N tables · N columns" count. (loadConnections also refreshStepState.)
    try { await post(`/connections/${tc}/sync`, {}); } catch {}
    await loadConnections();
    S.browse.offset = 0; await browse();
  } catch (e) { toast(e.message, "err"); }
});

async function browse(silent = false) {
  if (!S.model) return;
  // Populate the filter-column dropdown once, from the model's real fields.
  const sel = $("#fltCol");
  if (sel && sel.options.length <= 1) {
    sel.innerHTML = `<option value="">— any column —</option>` +
      S.model.fields.map((f) => `<option value="${esc(f.name)}">${esc(f.name)}</option>`).join("");
  }
  const body = { limit: S.browse.limit, offset: S.browse.offset };
  const col = sel ? sel.value : "";
  if (col) { body.filter_column = col; body.filter_op = $("#fltOp").value; body.filter_value = $("#fltVal").value; }
  try {
    const r = (await post(`/models/${S.model.id}/data`, body)).data;
    $("#browseCard").hidden = false;
    $("#browseTarget").textContent = `${r.target_schema}.${r.target_table} · ${r.materialized_as}`;
    const cols = r.data && r.data.length ? Object.keys(r.data[0]) : [];
    $("#browseTable").innerHTML = `<thead><tr>${cols.map((c) => `<th>${esc(c)}</th>`).join("")}</tr></thead><tbody>` +
      (r.data || []).map((row) => `<tr>${cols.map((c) => row[c] == null ? '<td class="null">null</td>' : `<td>${esc(row[c])}</td>`).join("")}</tr>`).join("") +
      `</tbody>`;
    if (!cols.length) $("#browseTable").innerHTML = `<tbody><tr><td class="empty">No rows match.</td></tr></tbody>`;
    $("#pageInfo").textContent = `${r.count ? r.offset + 1 : 0}–${r.offset + r.count}`;
  } catch (e) { if (!silent) toast(e.message, "err"); } // silent on auto-load (model not shipped yet)
}
$("#prevPage").addEventListener("click", () => { S.browse.offset = Math.max(0, S.browse.offset - S.browse.limit); browse(); });
$("#nextPage").addEventListener("click", () => { S.browse.offset += S.browse.limit; browse(); });
// Apply filter → reset to first page. Enter in the value box does the same.
$("#fltBtn").addEventListener("click", () => { S.browse.offset = 0; browse(); });
$("#fltVal").addEventListener("keydown", (e) => { if (e.key === "Enter") { S.browse.offset = 0; browse(); } });

/* ── STEP 4: auto-refresh schedule ───────────────────────────── */
const INTERVAL_LABELS = { 1800: "30 min", 3600: "1 hour", 86400: "1 day", 604800: "1 week" };

async function loadSchedule() {
  if (!S.model) return;
  const card = $("#scheduleCard");
  if (card) card.hidden = false;
  try {
    const r = (await get(`/models/${S.model.id}/schedule`)).data;
    $("#schedInterval").value = String(r.interval_seconds);
    renderSchedStatus(r);
  } catch {
    // 404 = no schedule — show "Off" state
    $("#schedInterval").value = "";
    renderSchedStatus(null);
  }
}

function renderSchedStatus(r) {
  const el = $("#schedStatus");
  if (!r) {
    el.innerHTML = `<span class="null">No auto-refresh set — output won't update automatically.</span>`;
    el.hidden = false;
    $("#schedBadge").textContent = "";
    return;
  }

  const lbl      = INTERVAL_LABELS[r.interval_seconds] || r.interval_seconds + "s";
  const lastRun  = r.last_run_at ? new Date(r.last_run_at).toLocaleString() : "—";
  const nextRun  = new Date(r.next_run_at).toLocaleString();
  const hasRun   = r.last_run_rows_upserted != null;
  const isErr    = !!r.last_run_error;

  // Row delta badge: compare upserted this run vs previous run
  let deltaBadge = "";
  if (hasRun && r.prev_run_rows_upserted != null) {
    const delta = r.last_run_rows_upserted - r.prev_run_rows_upserted;
    if (delta > 0)       deltaBadge = `<span class="run-delta run-delta-up">▲ +${delta}</span>`;
    else if (delta < 0)  deltaBadge = `<span class="run-delta run-delta-down">▼ ${delta}</span>`;
    else                 deltaBadge = `<span class="run-delta run-delta-same">= no change</span>`;
  }

  el.hidden = false;
  el.innerHTML = `
    <div class="sched-stats">
      <div class="stat ${isErr ? "bad" : "ok"}">
        <div class="n">${isErr ? "✗" : "●"}</div>
        <div class="l">${isErr ? "last run failed" : "active"}</div>
      </div>
      <div class="stat info">
        <div class="n">${esc(lbl)}</div>
        <div class="l">interval</div>
      </div>
      <div class="stat">
        <div class="n">${esc(lastRun)}</div>
        <div class="l">last run</div>
      </div>
      <div class="stat">
        <div class="n">${esc(nextRun)}</div>
        <div class="l">next run</div>
      </div>
      ${hasRun ? `
      <div class="stat ${isErr ? "" : "ok"}">
        <div class="n">${isErr ? "—" : r.last_run_rows_upserted} ${deltaBadge}</div>
        <div class="l">rows written</div>
      </div>` : ""}
      ${hasRun && r.last_run_rows_rejected > 0 ? `
      <div class="stat bad">
        <div class="n">${r.last_run_rows_rejected}</div>
        <div class="l">rows rejected</div>
      </div>` : ""}
    </div>
    ${isErr ? `<div class="run-error-msg">⚠ ${esc(r.last_run_error)}</div>` : ""}`;

  $("#schedBadge").textContent = lbl;
}

$("#schedSaveBtn").addEventListener("click", async () => {
  if (!S.model) return toast("select a model first", "err");
  const interval = $("#schedInterval").value;
  if (!interval) {
    try { await del(`/models/${S.model.id}/schedule`); } catch { /* 404 is fine */ }
    toast("schedule removed");
    renderSchedStatus(null);
  } else {
    try {
      const r = (await api("PUT", `/models/${S.model.id}/schedule`, { interval_seconds: Number(interval) })).data;
      toast(`schedule saved — every ${INTERVAL_LABELS[r.interval_seconds] || r.interval_seconds + "s"}`);
      renderSchedStatus(r);
    } catch (e) { toast(e.message, "err"); }
  }
});

$("#schedRunNowBtn").addEventListener("click", async () => {
  if (!S.model) return toast("select a model first", "err");
  const btn = $("#schedRunNowBtn");
  btn.disabled = true; btn.textContent = "Running…";
  try {
    const r = (await post(`/models/${S.model.id}/schedule/trigger`, {})).data;
    renderSchedStatus(r);
    S.browse.offset = 0; await browse();
    toast(r.last_run_error
      ? `Run finished with error — check the status panel`
      : `Run complete — ${r.last_run_rows_upserted ?? 0} rows written`);
  } catch (e) { toast(e.message, "err"); }
  finally { btn.disabled = false; btn.textContent = "⚡ Run now"; }
});

$("#schedRefreshBtn").addEventListener("click", async () => {
  if (!S.model) return;
  const btn = $("#schedRefreshBtn");
  btn.disabled = true; btn.textContent = "…";
  try {
    const r = (await get(`/models/${S.model.id}/schedule`)).data;
    $("#schedInterval").value = String(r.interval_seconds);
    renderSchedStatus(r);
    toast("schedule status refreshed");
  } catch {
    renderSchedStatus(null);
  } finally {
    btn.disabled = false; btn.textContent = "↻ Status";
  }
});

/* ── Boot ─────────────────────────────────────────────────────── */
(async function init() {
  await ping();
  setInterval(ping, 5000); // auto health check — dot stays live without the Check button
  try { await loadConnections(); await loadModels(); }
  catch { toast("API not reachable — check the base URL", "err"); }

  // Handle redirect-back from BigQuery OAuth flow.
  const params = new URLSearchParams(window.location.search);
  if (params.get("bq_connected")) {
    const name = params.get("bq_name") ? decodeURIComponent(params.get("bq_name")) : "BigQuery";
    toast(`✓ ${name} connected via Google — datasets discovered`);
    history.replaceState({}, "", window.location.pathname);
  }
  if (params.get("bq_error")) {
    toast(decodeURIComponent(params.get("bq_error")), "err");
    history.replaceState({}, "", window.location.pathname);
  }
})();
