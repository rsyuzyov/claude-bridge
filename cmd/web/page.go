package main

const pageHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#c65f32">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-title" content="Bridge">
<link rel="manifest" href="/manifest.webmanifest">
<link rel="icon" href="/icon-192.png" type="image/png">
<link rel="apple-touch-icon" href="/icon-192.png">
<title>Claude Bridge</title>
<style>
:root {
  color-scheme: light;
  --bg: #f7f4ee;
  --surface: #fffdf9;
  --surface-muted: #eee9e1;
  --text: #292723;
  --muted: #7b766d;
  --border: #e2dcd2;
  --accent: #c65f32;
  --accent-hover: #a94922;
  --accent-soft: #f6e7dc;
  --assistant: transparent;
  --danger: #b42318;
  --shadow: 0 4px 18px rgba(62, 51, 39, .07);
  --send-bg: #f6cfc4;
  --send-fg: #c45f32;
}
@media (prefers-color-scheme: dark) {
  :root {
    color-scheme: dark;
    --bg: #1e1d1a;
    --surface: #292824;
    --surface-muted: #35322c;
    --text: #f0ede7;
    --muted: #aaa49a;
    --border: #47433b;
    --accent: #ef956d;
    --accent-hover: #f7ad89;
    --accent-soft: #403029;
    --assistant: transparent;
    --danger: #ff8c84;
    --shadow: 0 4px 18px rgba(0, 0, 0, .22);
    --send-bg: #6a4036;
    --send-fg: #f6cfc4;
  }
}
* { box-sizing: border-box; }
html { min-height: 100%; background: var(--bg); }
body {
  margin: 0;
  min-height: 100vh;
  overflow-x: hidden;
  background: var(--bg);
  color: var(--text);
  font: 15px/1.45 system-ui, -apple-system, "Segoe UI", sans-serif;
}
button, textarea, input { font: inherit; }
button { cursor: pointer; }
button:disabled { cursor: wait; opacity: .6; }
.app { width: 100%; max-width: 760px; margin: 0 auto; padding: 6px 18px 26px; }
.topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  padding: 10px 0 12px;
  background: var(--bg);
}
.topbar-copy { flex: 1; min-width: 0; text-align: center; }
h1 { margin: 0; font-size: .95rem; font-weight: 650; line-height: 1.25; letter-spacing: -.01em; }
.subtitle { margin: 4px 0 0; color: var(--muted); font-size: .8rem; word-break: break-word; }
.activity-line { margin: 5px 0 0; color: var(--accent); font-size: .8rem; font-weight: 650; }
.icon-button {
  flex: 0 0 auto;
  min-width: 42px;
  min-height: 42px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--muted);
  font-size: 1.05rem;
}
.icon-button:hover { background: var(--surface-muted); color: var(--text); }
.session-menu { position: relative; flex: 0 0 auto; }
.session-gear { display: flex; align-items: center; justify-content: center; list-style: none; font-size: 1.15rem; }
.session-gear::-webkit-details-marker { display: none; }
.session-menu-list {
  position: absolute;
  top: 46px;
  right: 0;
  z-index: 30;
  min-width: 180px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.session-menu-list button {
  display: block;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text);
  text-align: left;
}
.session-menu-list button:hover { background: var(--surface-muted); }
.model-sheet {
  position: fixed;
  inset: 0;
  z-index: 40;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  padding: 16px;
  background: rgba(41, 39, 35, .35);
}
.model-sheet-card {
  width: min(480px, 100%);
  max-height: min(72vh, 560px);
  overflow: auto;
  padding: 16px;
  border-radius: 16px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.model-sheet-card h2 { margin: 0 0 8px; font-size: 1.05rem; }
.model-sheet-note { margin: 0 0 8px; color: var(--muted); font-size: .85rem; }
.model-option {
  display: block;
  width: 100%;
  margin-top: 8px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: transparent;
  color: var(--text);
  text-align: left;
}
.model-option strong, .model-option span { display: block; }
.model-option span { margin-top: 2px; color: var(--muted); font-size: .8rem; }
.model-option.model-current { border-color: var(--accent); background: var(--accent-soft); }
.model-option:disabled { opacity: .55; }
.model-sheet-actions { display: flex; gap: 8px; margin-top: 12px; }
.model-sheet-actions button {
  flex: 1;
  min-height: 42px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-muted);
  color: var(--text);
}
[hidden] { display: none !important; }
.session-grid { display: flex; flex-direction: column; min-width: 0; }
.project-group { min-width: 0; max-width: 100%; border-top: 1px solid var(--border); }
.project-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
  max-width: 100%;
  min-height: 40px;
  padding: 10px 4px 4px 2px;
  border: 0;
  background: transparent;
  color: var(--muted);
  text-align: left;
  font-size: .78rem;
  font-weight: 650;
}
.project-marker { flex: 0 0 auto; width: 12px; }
.project-label {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--text);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.project-count { flex: 0 0 auto; }
.session-card {
  display: block;
  width: 100%;
  min-width: 0;
  max-width: 100%;
  min-height: 44px;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--text);
  text-align: left;
  overflow: hidden;
}
.session-card:hover { background: var(--surface-muted); }
.session-card:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.session-line {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto auto;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
  min-height: 44px;
  padding: 8px 4px 8px 18px;
}
.session-name {
  min-width: 0;
  overflow: hidden;
  font-weight: 650;
  font-size: .95rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.session-time { flex: 0 0 auto; color: var(--muted); font-size: .75rem; font-variant-numeric: tabular-nums; white-space: nowrap; }
.badge { display: inline-flex; flex: 0 0 auto; align-items: center; color: var(--accent); font-size: .75rem; font-weight: 650; white-space: nowrap; }
.session-chevron { flex: 0 0 auto; color: var(--muted); font-size: 1.25rem; line-height: 1; }
.empty, .error-box { padding: 22px; border: 1px dashed var(--border); border-radius: 14px; color: var(--muted); text-align: center; }
.error-box { border-style: solid; color: var(--danger); }
.feed { display: flex; flex-direction: column; gap: 16px; padding: 6px 0 18px; }
.message { max-width: 92%; padding: 2px 0; border-radius: 18px; overflow: hidden; word-break: break-word; }
.message.assistant { width: 100%; max-width: 100%; margin-right: 0; padding: 2px 0; border-radius: 0; background: var(--assistant); }
.message.user, .message.phone { margin-left: auto; padding: 10px 14px; background: var(--surface-muted); border: 0; border-bottom-right-radius: 6px; }
.message.phone { border: 1px solid var(--accent-soft); }
.message-meta { margin-bottom: 5px; color: var(--muted); font-size: .7rem; white-space: normal; }
.message-text { overflow-wrap: anywhere; }
.message-text.plain { white-space: pre-wrap; }
.message-text > :first-child { margin-top: 0; }
.message-text > :last-child { margin-bottom: 0; }
.message-text p, .message-text ul, .message-text ol, .message-text blockquote { margin: .55em 0; }
.message-text ul, .message-text ol { padding-left: 1.5em; }
.message-text a { color: var(--accent); }
.message-text code {
  padding: .12em .32em;
  border-radius: 5px;
  background: var(--surface-muted);
  font: .9em/1.45 ui-monospace, SFMono-Regular, Consolas, "Liberation Mono", monospace;
}
.message-text pre {
  max-width: 100%;
  margin: .65em 0;
  padding: 10px;
  overflow-x: auto;
  border-radius: 9px;
  background: var(--surface-muted);
}
.message-text pre code { padding: 0; background: transparent; white-space: pre; }
.message-text blockquote { padding-left: 10px; border-left: 3px solid var(--border); color: var(--muted); }
.message-text table { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; }
.message-text th, .message-text td { padding: 5px 9px; border: 1px solid var(--border); text-align: left; }
.message-text img { max-width: 100%; height: auto; }
.transcript-details {
  width: 100%;
  overflow: hidden;
  border: 0;
  border-bottom: 1px solid var(--border);
  border-radius: 0;
  background: transparent;
}
.transcript-details summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 38px;
  padding: 8px 2px;
  color: var(--muted);
  cursor: pointer;
  font-size: .82rem;
  list-style-position: inside;
}
.transcript-details summary::-webkit-details-marker { display: none; }
.transcript-details summary::before { content: "›"; flex: 0 0 auto; color: var(--accent); font-size: 1.2rem; line-height: 1; transition: transform .15s ease; }
.transcript-details[open] summary::before { transform: rotate(90deg); }
.transcript-details summary:hover { color: var(--text); }
.detail-summary-title { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.transcript-details.thinking .detail-summary-title { font-style: italic; }
.transcript-details.compact .detail-summary-title { color: var(--accent); font-weight: 650; }
.transcript-details.task-result .detail-summary-title { color: var(--text); font-weight: 650; }
.task-result-meta { margin: 0 0 8px; color: var(--muted); font-size: .75rem; }
.detail-time { flex: 0 0 auto; font-size: .7rem; }
.detail-body { max-height: 65vh; padding: 0 10px 12px 20px; overflow: auto; }
.detail-label { margin: 10px 0 5px; color: var(--muted); font-size: .72rem; font-weight: 700; text-transform: uppercase; }
.detail-text { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--muted); }
.detail-code {
  margin: 0;
  padding: 10px;
  overflow-x: auto;
  border-radius: 8px;
  background: var(--surface-muted);
  white-space: pre;
  font: .8rem/1.45 ui-monospace, SFMono-Regular, Consolas, "Liberation Mono", monospace;
}
.permission-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
.permission-input { max-height: 40vh; white-space: pre-wrap; overflow-wrap: anywhere; }
.permission-note { color: var(--muted); font-size: .8rem; }
.pending-area { display: flex; flex-direction: column; gap: 12px; margin-bottom: 4px; }
.pending-area:empty { display: none; }
.question-card {
  padding: 16px;
  border: 1px solid var(--accent);
  border-radius: 16px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.question-card.answered { border-color: var(--border); box-shadow: none; }
.question-card.answered .option { cursor: default; }
.question-title { margin: 0 0 12px; font-size: 1rem; }
.question-block { margin: 0 0 14px; padding: 0; border: 0; }
.question-block:last-of-type { margin-bottom: 4px; }
.question-block legend { width: 100%; padding: 0; font-weight: 650; }
.question-header { display: block; margin-bottom: 4px; color: var(--accent); font-size: .72rem; font-weight: 800; letter-spacing: .06em; text-transform: uppercase; }
.option {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-top: 8px;
  padding: 11px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--surface-muted);
  cursor: pointer;
}
.option:has(input:checked) { border-color: var(--accent); background: var(--accent-soft); }
.option input { flex: 0 0 auto; width: 18px; height: 18px; margin: 2px 0 0; accent-color: var(--accent); }
.option-label { display: block; font-weight: 650; }
.option-description { display: block; margin-top: 2px; color: var(--muted); font-size: .82rem; }
.custom-answer {
  width: 100%;
  min-height: 42px;
  margin-top: 8px;
  padding: 9px 11px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
  color: var(--text);
}
.primary-button {
  min-height: 44px;
  padding: 10px 18px;
  border: 0;
  border-radius: 12px;
  background: var(--accent);
  color: #fff;
  font-weight: 700;
}
.primary-button:hover { background: var(--accent-hover); }
.form-status { min-height: 20px; margin-top: 8px; color: var(--danger); font-size: .82rem; }
.answer-line { margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--border); }
.answer-line strong { color: var(--accent); }
.composer {
  position: sticky;
  bottom: 12px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 8px;
  padding: 8px 8px 6px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.composer:has(.permission-picker[open]) { z-index: 30; }
.composer-toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.composer-model {
  min-width: 0;
  max-width: calc(100% - 92px);
  padding: 5px 10px;
  border: 0;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--text);
  font-size: .78rem;
  line-height: 1.2;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agents-button {
  display: flex; align-items: center; gap: 4px; flex: 0 0 auto;
  padding: 4px 7px; border: 0; border-radius: 999px;
  background: var(--surface-muted); color: var(--text); font-size: .7rem; white-space: nowrap;
}
.status-dot { display: inline-block; flex: 0 0 auto; width: 7px; height: 7px; border-radius: 50%; background: var(--muted); }
.status-dot.running { background: #7acb83; }
.status-dot.failed { background: var(--danger); }
.jobs-dialog {
  width: min(760px, calc(100vw - 32px)); max-height: calc(100dvh - 48px);
  padding: 18px; border: 1px solid var(--border); border-radius: 10px;
  background: var(--surface); color: var(--text); box-shadow: var(--shadow);
}
.jobs-dialog::backdrop { background: rgba(0, 0, 0, .65); }
.image-dialog { width: min(920px, calc(100vw - 32px)); }
.image-viewer { display: flex; align-items: center; justify-content: center; min-height: 120px; margin-top: 8px; }
.image-viewer img { max-width: 100%; max-height: 76dvh; object-fit: contain; border-radius: 8px; }
.image-error { margin: 24px 8px; color: var(--danger); font-size: .85rem; text-align: center; }
.image-chip {
  display: inline-flex; align-items: center; gap: 6px; align-self: flex-start; max-width: 92%;
  min-height: 34px; padding: 5px 12px; border: 1px solid var(--border); border-radius: 999px;
  background: var(--surface-muted); color: var(--text); font-size: .78rem;
}
.image-chip.own { align-self: flex-end; }
.image-chip:hover { border-color: var(--accent); }
.image-chip-icon { flex: 0 0 auto; color: var(--accent); }
.image-chip-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.jobs-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.jobs-heading h2 { margin: 0; font-size: 1rem; font-weight: 600; }
.jobs-close { border: 0; background: transparent; color: var(--text); padding: 4px 8px; font-size: 1.25rem; }
.jobs-summary { margin: 8px 0 16px; color: var(--muted); font-size: .8rem; }
.jobs-content { max-height: 65dvh; overflow: auto; padding: 1px; }
.agent-map { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 32px; align-items: center; }
.agent-root { position: relative; }
.agent-root::after { content: ""; position: absolute; top: 50%; left: 100%; width: 16px; border-top: 1px solid var(--border); }
.agent-map.empty { grid-template-columns: minmax(0, 1fr); }
.agent-map.empty .agent-root::after, .agent-map.empty .agent-children { display: none; }
.agent-children { position: relative; display: flex; flex-direction: column; gap: 8px; }
.agent-children::before { content: ""; position: absolute; left: -16px; top: 24px; bottom: 24px; border-left: 1px solid var(--border); }
.job-node {
  position: relative; display: block; width: 100%; min-width: 0; padding: 8px 10px;
  border: 1px solid var(--border); border-radius: 5px; background: var(--surface); color: var(--text); text-align: left;
}
button.job-node:hover, .job-node[aria-pressed="true"] { background: var(--surface-muted); border-color: var(--muted); }
.agent-children .job-node::before { content: ""; position: absolute; right: 100%; top: 50%; width: 16px; border-top: 1px solid var(--border); }
.job-name { display: flex; align-items: center; gap: 6px; min-width: 0; font-size: .8rem; }
.job-name-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.job-status { display: block; margin: 3px 0 0 13px; color: var(--muted); font-size: .7rem; }
.background-jobs { margin-top: 20px; padding-top: 12px; border-top: 1px solid var(--border); }
.background-jobs h3 { margin: 0 0 10px; font-size: .85rem; font-weight: 600; }
.background-jobs-list { display: grid; gap: 8px; }
.job-details { margin-top: 14px; padding: 12px; border: 1px solid var(--border); border-radius: 6px; font-size: .8rem; overflow-wrap: anywhere; }
.job-details strong { display: block; margin-bottom: 6px; }
.job-details p { margin: 5px 0; }
.permission-picker { position: relative; margin-left: auto; min-width: 0; max-width: 38%; flex: 0 1 auto; }
.permission-mode {
  display: flex; align-items: center; gap: 5px; min-width: 0; padding: 5px 2px;
  border: 0; background: transparent; color: var(--text); font-size: .7rem; cursor: pointer; list-style: none;
}
.permission-mode::-webkit-details-marker { display: none; }
.permission-mode[aria-disabled="true"] { opacity: .6; cursor: wait; }
.mode-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mode-icon { width: 16px; height: 16px; flex: 0 0 auto; display: inline-flex; }
.mode-icon svg { width: 100%; height: 100%; }
.mode-menu {
  position: absolute; right: -40px; bottom: calc(100% + 10px); z-index: 35;
  width: 310px; max-width: calc(100vw - 44px); max-height: 65dvh; overflow-y: auto;
  padding: 5px; border: 1px solid var(--border); border-radius: 10px; background: var(--surface); box-shadow: var(--shadow);
}
.mode-menu-title { padding: 6px 9px; color: var(--muted); font-size: .75rem; }
.mode-option { display: flex; align-items: flex-start; gap: 9px; width: 100%; border: 0; border-radius: 6px; padding: 9px; background: transparent; color: var(--text); text-align: left; }
.mode-option:hover, .mode-option:focus-visible { background: var(--surface-muted); }
.mode-option:disabled { cursor: not-allowed; opacity: .55; }
.mode-option .mode-icon { margin-top: 2px; }
.mode-option-copy { flex: 1; min-width: 0; font-size: .82rem; }
.mode-option-copy small { display: block; margin-top: 2px; font-size: .73rem; color: var(--muted); }
.mode-check { width: 16px; font-size: .9rem; }
@media (max-width: 520px) {
  .jobs-dialog { padding: 14px; }
  .agent-map { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .agent-root::after { top: 100%; left: 16px; width: 0; height: 16px; border-top: 0; border-left: 1px solid var(--border); }
  .agent-children { margin-left: 32px; }
  .agent-children::before { top: -16px; }
  .composer-toolbar { gap: 4px; }
  .composer-model { padding: 5px 7px; font-size: .7rem; }
  .permission-picker { max-width: 31%; }
}
@media (max-width: 360px) {
  .jobs-background-count { display: none; }
}
.send-button {
  flex: 0 0 auto;
  width: 34px;
  height: 34px;
  margin-left: auto;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: var(--send-bg);
  color: var(--send-fg);
  font-size: 1.15rem;
  line-height: 1;
}
.send-button:hover { filter: brightness(0.96); }
.send-button.ready { background: #e25b4a; color: #fff; }
.send-button.ready:hover { filter: brightness(0.94); }
.send-button.stop {
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: #e25b4a;
  color: transparent;
}
.send-button.stop::after {
  content: "";
  width: 10px;
  height: 10px;
  border-radius: 2px;
  background: #fff;
}
.send-button:disabled { opacity: .55; }
.attachment-picker { position: relative; flex: 0 0 auto; }
.composer-toolbar .attachment-plus { min-width: 32px; min-height: 32px; font-size: 1.35rem; }
.attachment-plus { display: flex; align-items: center; justify-content: center; cursor: pointer; list-style: none; font-size: 1.45rem; }
.attachment-plus::-webkit-details-marker { display: none; }
.attachment-menu {
  position: absolute;
  bottom: 50px;
  left: 0;
  z-index: 30;
  min-width: 190px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--surface);
  box-shadow: var(--shadow);
}
.attachment-menu button {
  display: block;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text);
  text-align: left;
}
.attachment-menu button:hover { background: var(--surface-muted); }
.attachment-list { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 8px; }
.attachment-list:empty { display: none; }
.attachment-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 4px 6px 4px 9px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--muted);
  font-size: .78rem;
}
.attachment-name { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.attachment-remove { padding: 2px 5px; border: 0; background: transparent; color: var(--muted); }
.attachment-remove:hover { color: var(--danger); }
.composer textarea {
  width: 100%;
  min-width: 0;
  min-height: 42px;
  max-height: 160px;
  resize: none;
  padding: 6px 6px 2px;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--text);
  font: inherit;
}
.composer textarea::placeholder { color: var(--muted); opacity: .85; }
.global-status { min-height: 22px; margin: 8px 0; color: var(--danger); font-size: .85rem; }
.older-area { display: flex; justify-content: center; }
.older-area:has(button[hidden]) { display: none; }
.older-button {
  min-height: 36px;
  margin: 2px 0 8px;
  padding: 6px 16px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface);
  color: var(--muted);
  font-size: .8rem;
}
.older-button:hover { border-color: var(--accent); color: var(--accent); }
.scroll-controls {
  position: fixed;
  right: max(8px, calc((100vw - 760px) / 2 + 8px));
  bottom: 104px;
  z-index: 25;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.scroll-button {
  width: 40px;
  height: 40px;
  border: 1px solid var(--border);
  border-radius: 50%;
  background: var(--surface);
  color: var(--muted);
  box-shadow: var(--shadow);
  font-size: 1.05rem;
}
.scroll-button:hover { background: var(--surface-muted); color: var(--accent); }
@media (max-width: 600px) {
  .app { padding: 4px 12px 18px; }
  .topbar { margin-bottom: 6px; padding: 8px 0 10px; }
  .message { max-width: 96%; }
  .message.assistant { max-width: 100%; }
  .composer { bottom: 6px; padding: 8px 8px 6px; border-radius: 16px; }
  .composer textarea { max-height: 120px; font-size: 16px; }
  .scroll-controls { bottom: 128px; }
  .scroll-button { width: 38px; height: 38px; }
}
</style>
</head>
<body>
<div class="app">
  <header class="topbar">
    <button id="backButton" class="icon-button" type="button" aria-label="К списку сессий" hidden>‹</button>
    <div class="topbar-copy">
      <h1 id="pageTitle">Claude Bridge</h1>
      <p id="pageSubtitle" class="subtitle">Сессии Claude на этом компьютере</p>
      <p id="activityLine" class="activity-line" hidden></p>
    </div>
    <details id="sessionMenu" class="session-menu" hidden>
      <summary class="icon-button session-gear" aria-label="Настройки сессии">⚙</summary>
      <div class="session-menu-list">
        <button id="renameButton" type="button">Переименовать</button>
        <button id="modelButton" type="button">Модель</button>
        <button id="detailToggle" type="button" aria-pressed="false">Подробно</button>
      </div>
    </details>
  </header>
  <main>
    <div id="globalStatus" class="global-status" role="alert"></div>
    <section id="sessionsView">
      <div id="sessionList" class="session-grid"></div>
    </section>
    <section id="sessionView" hidden>
      <div class="older-area"><button id="loadOlderButton" class="older-button" type="button" hidden>Загрузить ранние сообщения</button></div>
      <div id="feed" class="feed"></div>
      <div id="pendingArea" class="pending-area"></div>
      <form id="composer" class="composer">
        <div id="attachmentList" class="attachment-list" aria-label="Выбранные вложения"></div>
        <textarea id="messageInput" aria-label="Сообщение в сессию" placeholder="Сообщение…" title="Ctrl+Enter — отправить"></textarea>
        <div class="composer-toolbar">
          <details id="attachmentPicker" class="attachment-picker">
            <summary class="icon-button attachment-plus" aria-label="Добавить вложение">+</summary>
            <div class="attachment-menu">
              <button id="fileButton" type="button">Файл</button>
              <button id="imageButton" type="button">Изображение</button>
              <button id="photoButton" type="button">Фото с камеры</button>
            </div>
          </details>
          <button id="jobsButton" class="agents-button" type="button" aria-haspopup="dialog" aria-controls="jobsPanel"><span class="status-dot" aria-hidden="true"></span><span id="jobsButtonLabel">0 agents</span></button>
          <button id="composerModel" class="composer-model" type="button">Модель</button>
          <details id="permissionPicker" class="permission-picker">
            <summary id="permissionModeButton" class="permission-mode" aria-haspopup="menu" aria-expanded="false" aria-controls="permissionModeMenu">
              <span id="permissionModeIcon" class="mode-icon" aria-hidden="true"></span><span id="permissionModeLabel" class="mode-label">Режим</span>
            </summary>
            <div id="permissionModeMenu" class="mode-menu" role="menu" aria-label="Режимы">
              <div class="mode-menu-title">Modes</div>
              <div id="permissionModeOptions" role="none"></div>
            </div>
          </details>
          <select id="permissionMode" hidden aria-label="Режим разрешений">
            <option value="" disabled>Режим неизвестен</option>
            <option value="manual">Manual</option>
            <option value="plan">Plan</option>
            <option value="acceptEdits">Edit automatically</option>
          </select>
          <button id="sendButton" class="send-button" type="submit" aria-label="Отправить">↑</button>
        </div>
        <input id="fileInput" type="file" multiple hidden>
        <input id="imageInput" type="file" accept="image/*" multiple hidden>
        <input id="photoInput" type="file" accept="image/*" capture="environment" hidden>
      </form>
      <nav id="scrollControls" class="scroll-controls" aria-label="Навигация по истории" hidden>
        <button id="scrollTopButton" class="scroll-button" type="button" aria-label="В начало истории" title="В начало">↑</button>
        <button id="scrollBottomButton" class="scroll-button" type="button" aria-label="В конец истории" title="В конец">↓</button>
      </nav>
    </section>
  </main>
</div>
<dialog id="jobsPanel" class="jobs-dialog" aria-labelledby="jobsTitle" aria-describedby="jobsSummary">
  <div class="jobs-heading"><h2 id="jobsTitle">Agent map</h2><button id="jobsCloseButton" class="jobs-close" type="button" aria-label="Закрыть карту агентов">×</button></div>
  <p id="jobsSummary" class="jobs-summary">0 agents · нажми на карточку для подробностей</p>
  <div id="jobsContent" class="jobs-content">
    <div id="agentMap" class="agent-map empty"><div id="jobsRoot" class="agent-root"></div><div id="jobsList" class="agent-children"></div></div>
    <section id="backgroundJobs" class="background-jobs" hidden><h3>Фоновые задания</h3><div id="backgroundJobsList" class="background-jobs-list"></div></section>
    <div id="jobDetails" class="job-details" hidden></div>
    <p class="permission-note">По доступным событиям; старые записи могут отсутствовать.</p>
  </div>
</dialog>
<dialog id="imagePanel" class="jobs-dialog image-dialog" aria-labelledby="imageTitle">
  <div class="jobs-heading"><h2 id="imageTitle">Изображение</h2><button id="imageCloseButton" class="jobs-close" type="button" aria-label="Закрыть просмотр изображения">×</button></div>
  <div class="image-viewer"><img id="imageView" alt="Изображение из истории сессии"><p id="imageError" class="image-error" hidden>Изображение недоступно: файл не найден или удален.</p></div>
</dialog>
<div id="modelSheet" class="model-sheet" hidden>
  <div class="model-sheet-card" role="dialog" aria-modal="true" aria-labelledby="modelSheetTitle">
    <h2 id="modelSheetTitle">Модель</h2>
    <p id="modelSheetNote" class="model-sheet-note">Запрашиваю список…</p>
    <div id="modelList"></div>
    <div class="model-sheet-actions">
      <button id="modelDefaultButton" type="button">По умолчанию</button>
      <button id="modelCloseButton" type="button">Закрыть</button>
    </div>
  </div>
</div>
<script>
(function () {
  "use strict";
  const state = {
    pid: null,
    key: null,
    loadingSessions: false,
    loadingFeed: false,
    feedSignature: "",
    pendingSignature: "",
    attachments: [],
    scrollToBottomOnNextRender: false,
    sessions: [],
    collapsedProjects: {},
    detailed: readDetailedMode(),
    history: null,
    busy: false,
    catalog: [],
    selectedModel: "",
    modelHoldUntil: 0,
    permissionMode: "",
    changingMode: false,
    modeVersion: 0,
    jobs: [],
    selectedJobID: "",
    olderItems: [],
    tailItems: [],
    olderCursor: "",
    pagedOlder: false,
    loadingOlder: false,
    olderRequestSeq: 0
  };
  const maxAttachments = 4;
  const maxAttachmentBytes = 10 * 1024 * 1024;
  const maxTotalAttachmentBytes = 20 * 1024 * 1024;
  const elements = {
    back: document.getElementById("backButton"),
    sessionMenu: document.getElementById("sessionMenu"),
    rename: document.getElementById("renameButton"),
    modelButton: document.getElementById("modelButton"),
    modelSheet: document.getElementById("modelSheet"),
    modelNote: document.getElementById("modelSheetNote"),
    modelList: document.getElementById("modelList"),
    modelDefault: document.getElementById("modelDefaultButton"),
    modelClose: document.getElementById("modelCloseButton"),
    composerModel: document.getElementById("composerModel"),
    permissionMode: document.getElementById("permissionMode"),
    permissionPicker: document.getElementById("permissionPicker"),
    permissionModeButton: document.getElementById("permissionModeButton"),
    permissionModeIcon: document.getElementById("permissionModeIcon"),
    permissionModeLabel: document.getElementById("permissionModeLabel"),
    permissionModeOptions: document.getElementById("permissionModeOptions"),
    permissionModeMenu: document.getElementById("permissionModeMenu"),
    title: document.getElementById("pageTitle"),
    subtitle: document.getElementById("pageSubtitle"),
    detailToggle: document.getElementById("detailToggle"),
    activity: document.getElementById("activityLine"),
    status: document.getElementById("globalStatus"),
    sessionsView: document.getElementById("sessionsView"),
    sessionView: document.getElementById("sessionView"),
    sessionList: document.getElementById("sessionList"),
    pendingArea: document.getElementById("pendingArea"),
    jobsPanel: document.getElementById("jobsPanel"),
    imagePanel: document.getElementById("imagePanel"),
    imageView: document.getElementById("imageView"),
    imageError: document.getElementById("imageError"),
    imageTitle: document.getElementById("imageTitle"),
    imageClose: document.getElementById("imageCloseButton"),
    jobsButton: document.getElementById("jobsButton"),
    jobsButtonLabel: document.getElementById("jobsButtonLabel"),
    jobsClose: document.getElementById("jobsCloseButton"),
    jobsContent: document.getElementById("jobsContent"),
    agentMap: document.getElementById("agentMap"),
    jobsRoot: document.getElementById("jobsRoot"),
    jobsSummary: document.getElementById("jobsSummary"),
    jobsList: document.getElementById("jobsList"),
    backgroundJobs: document.getElementById("backgroundJobs"),
    backgroundJobsList: document.getElementById("backgroundJobsList"),
    jobDetails: document.getElementById("jobDetails"),
    feed: document.getElementById("feed"),
    composer: document.getElementById("composer"),
    messageInput: document.getElementById("messageInput"),
    sendButton: document.getElementById("sendButton"),
    attachmentPicker: document.getElementById("attachmentPicker"),
    attachmentList: document.getElementById("attachmentList"),
    fileButton: document.getElementById("fileButton"),
    imageButton: document.getElementById("imageButton"),
    photoButton: document.getElementById("photoButton"),
    fileInput: document.getElementById("fileInput"),
    imageInput: document.getElementById("imageInput"),
    photoInput: document.getElementById("photoInput"),
    scrollControls: document.getElementById("scrollControls"),
    scrollTop: document.getElementById("scrollTopButton"),
    scrollBottom: document.getElementById("scrollBottomButton"),
    loadOlder: document.getElementById("loadOlderButton")
  };

  function cleanAccessKeyFromUrl() {
    try {
      const cleanUrl = new URL(window.location.href);
      if (cleanUrl.searchParams.has("key")) {
        cleanUrl.searchParams.delete("key");
        window.history.replaceState(null, "", cleanUrl.pathname + cleanUrl.search + cleanUrl.hash);
      }
    } catch (error) {
      // URL уже доступен; очистка адресной строки не влияет на работу страницы.
    }
  }

  async function api(path, options) {
    const response = await fetch(path, options);
    if (!response.ok) {
      const message = await response.text();
      throw new Error(message.trim() || ("HTTP " + response.status));
    }
    return response.json();
  }

  function formatTime(milliseconds) {
    if (!milliseconds) return "";
    const moment = new Date(milliseconds);
    const now = new Date();
    const sameDay = moment.getFullYear() === now.getFullYear()
      && moment.getMonth() === now.getMonth()
      && moment.getDate() === now.getDate();
    if (sameDay) {
      return moment.toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" });
    }
    return moment.toLocaleString("ru-RU", {
      day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit"
    });
  }

  function projectNameFromPath(workingDirectory) {
    const trimmed = String(workingDirectory || "").replace(/[\\/]+$/, "");
    if (!trimmed) return "Без проекта";
    const parts = trimmed.split(/[\\/]/);
    return parts[parts.length - 1] || trimmed;
  }

  function groupSessionsByProject(sessions) {
    const groups = [];
    const indexByProject = {};
    for (const session of sessions) {
      const projectKey = session.cwd || session.project || "Без проекта";
      const projectName = session.project || projectNameFromPath(session.cwd);
      if (indexByProject[projectKey] === undefined) {
        indexByProject[projectKey] = groups.length;
        groups.push({ project: projectName, key: projectKey, sessions: [] });
      }
      groups[indexByProject[projectKey]].sessions.push(session);
    }
    return groups;
  }

  function readDetailedMode() {
    try {
      return window.localStorage.getItem("bridgeDetailed") === "1";
    } catch (error) {
      return false;
    }
  }

  function writeDetailedMode(enabled) {
    try {
      window.localStorage.setItem("bridgeDetailed", enabled ? "1" : "0");
    } catch (error) {
      // Выбор останется до перезагрузки, если хранилище недоступно.
    }
  }

  function updateDetailToggle() {
    elements.detailToggle.setAttribute("aria-pressed", state.detailed ? "true" : "false");
    elements.detailToggle.textContent = state.detailed ? "Кратко" : "Подробно";
  }

  function isServiceBlock(item) {
    return item.kind === "thinking" || item.kind === "tool";
  }

  function setStatus(message) {
    elements.status.textContent = message || "";
  }

  function currentRoute() {
    const parameters = new URLSearchParams(window.location.hash.slice(1));
    const pidValue = Number(parameters.get("pid"));
    if (Number.isInteger(pidValue) && pidValue > 0) return { pid: pidValue, key: null };
    const keyValue = parameters.get("key");
    if (keyValue && /^arch-[0-9a-f]{64}$/.test(keyValue)) return { pid: null, key: keyValue };
    return { pid: null, key: null };
  }

  function route() {
    const target = currentRoute();
    state.pid = target.pid;
    state.key = target.key;
    state.feedSignature = "";
    state.pendingSignature = "";
    state.history = null;
    state.selectedJobID = "";
    state.olderItems = [];
    state.tailItems = [];
    state.olderCursor = "";
    state.pagedOlder = false;
    state.loadingOlder = false;
    // Инвалидирует in-flight запрос догрузки: его finally не тронет новый маршрут.
    state.olderRequestSeq++;
    elements.jobsPanel.close();
    elements.imagePanel.close();
    elements.permissionPicker.open = false;
    renderJobs([]);
    state.attachments = [];
    state.busy = false;
    state.catalog = [];
    state.selectedModel = "";
    state.modelHoldUntil = 0;
    state.modeVersion++;
    state.changingMode = false;
    elements.permissionMode.disabled = false;
    setPermissionModeLabel("");
    renderAttachmentList();
    setStatus("");
    const detail = state.pid !== null || state.key !== null;
    state.scrollToBottomOnNextRender = detail;
    elements.scrollControls.hidden = true;
    elements.back.hidden = !detail;
    elements.sessionMenu.hidden = !detail;
    // В архиве меню остается ради «Подробно», действия живой сессии скрыты.
    elements.rename.hidden = state.pid === null;
    elements.modelButton.hidden = state.pid === null;
    elements.composer.hidden = state.pid === null;
    if (!detail) elements.sessionMenu.open = false;
    closeModelSheet();
    updateDetailToggle();
    updateOlderButton();
    elements.sessionsView.hidden = detail;
    elements.sessionView.hidden = !detail;
    if (!detail) {
      elements.activity.hidden = true;
      elements.activity.textContent = "";
    }
    if (state.pid !== null) {
      elements.title.textContent = "Сессия " + state.pid;
      elements.subtitle.textContent = "Загрузка…";
      setComposerModelLabel("Модель");
      loadSessionDetails();
      refreshFeed();
      refreshComposerModel();
    } else if (state.key !== null) {
      elements.title.textContent = "Сохраненный диалог";
      elements.subtitle.textContent = "Загрузка…";
      loadSessionDetails();
      refreshFeed();
    } else {
      elements.title.textContent = "Claude Bridge";
      elements.subtitle.textContent = "Сессии Claude на этом компьютере";
      refreshSessions();
    }
  }

  async function refreshSessions() {
    if (state.pid !== null || state.key !== null || state.loadingSessions) return;
    state.loadingSessions = true;
    try {
      const sessions = await api("/api/sessions");
      if (state.pid !== null || state.key !== null) return;
      state.sessions = sessions;
      renderSessions(sessions);
      setStatus("");
    } catch (error) {
      if (state.pid === null && state.key === null) setStatus(error.message);
    } finally {
      state.loadingSessions = false;
    }
  }

  function renderSessions(sessions) {
    elements.sessionList.replaceChildren();
    if (!sessions.length) {
      const empty = document.createElement("div");
      empty.className = "empty";
      empty.textContent = "Нет ни живых, ни сохраненных сессий. Откройте панель Claude и обновите список.";
      elements.sessionList.append(empty);
      return;
    }
    for (const group of groupSessionsByProject(sessions)) {
      elements.sessionList.append(renderProjectGroup(group));
    }
  }

  function renderProjectGroup(group) {
    const section = document.createElement("section");
    section.className = "project-group";
    const collapsed = !!state.collapsedProjects[group.key];
    const toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "project-toggle";
    toggle.setAttribute("aria-expanded", collapsed ? "false" : "true");
    const marker = document.createElement("span");
    marker.className = "project-marker";
    marker.setAttribute("aria-hidden", "true");
    marker.textContent = collapsed ? "▸" : "▾";
    const label = document.createElement("span");
    label.className = "project-label";
    label.textContent = group.project;
    const count = document.createElement("span");
    count.className = "project-count";
    count.textContent = String(group.sessions.length);
    toggle.append(marker, label, count);
    toggle.addEventListener("click", function () {
      state.collapsedProjects[group.key] = !collapsed;
      renderSessions(state.sessions);
    });
    section.append(toggle);
    if (!collapsed) {
      for (const session of group.sessions) {
        section.append(renderSessionRow(session));
      }
    }
    return section;
  }

  function renderSessionRow(session) {
    const isHistory = session.status === "history";
    const card = document.createElement("button");
    card.type = "button";
    card.className = "session-card";
    card.title = session.cwd || "";
    const line = document.createElement("span");
    line.className = "session-line";
    card.addEventListener("click", function () {
      window.location.hash = isHistory ? ("key=" + session.key) : ("pid=" + session.pid);
    });

    const name = document.createElement("span");
    name.className = "session-name";
    name.textContent = session.name || (isHistory ? "Сохраненный диалог" : ("Сессия " + session.pid));
    line.append(name);

    const statusText = isHistory ? "История" : (session.pending ? ("Вопросов: " + session.pending) : (session.activity || ""));
    const statusBadge = document.createElement("span");
    statusBadge.className = "badge";
    statusBadge.textContent = statusText;
    line.append(statusBadge);

    const activityTime = formatTime(session.dialogAt || session.startedAt * 1000);
    const activity = document.createElement("span");
    activity.className = "session-time";
    activity.textContent = activityTime;
    line.append(activity);

    const chevron = document.createElement("span");
    chevron.className = "session-chevron";
    chevron.setAttribute("aria-hidden", "true");
    chevron.textContent = "›";
    line.append(chevron);
    card.append(line);
    return card;
  }

  async function loadSessionDetails() {
    try {
      const sessions = await api("/api/sessions");
      const session = sessions.find(function (candidate) {
        return state.pid !== null ? candidate.pid === state.pid : candidate.key === state.key;
      });
      if (!session) return;
      if (state.pid !== null) {
        if (session.pid !== state.pid) return;
        elements.title.textContent = session.name || ("Сессия " + state.pid);
        elements.subtitle.textContent = session.cwd || (session.sessionId || "pid " + state.pid);
      } else {
        if (state.key === null || session.key !== state.key) return;
        elements.title.textContent = session.name || "Сохраненный диалог";
        elements.subtitle.textContent = (session.cwd || session.sessionId || "История") + " — только чтение";
      }
    } catch (error) {
      // Основной feed остается доступен, даже если краткие сведения не загрузились.
    }
  }

  function feedPath() {
    return state.pid !== null ? ("/api/feed?pid=" + state.pid) : ("/api/feed?key=" + encodeURIComponent(state.key));
  }

  function tagImageScope(items, scope) {
    for (const item of items || []) item.imageScope = scope;
  }

  async function refreshFeed() {
    if ((state.pid === null && state.key === null) || state.loadingFeed) return;
    state.loadingFeed = true;
    const requestedPid = state.pid;
    const requestedKey = state.key;
    const requestedModeVersion = state.modeVersion;
    try {
      const history = await api(feedPath());
      if (state.pid !== requestedPid || state.key !== requestedKey || state.modeVersion !== requestedModeVersion) return;
      const scope = requestedPid !== null ? ("pid=" + requestedPid) : ("key=" + requestedKey);
      tagImageScope(history.items, scope);
      tagImageScope(history.pending, scope);
      const freshItems = history.items || [];
      if (state.pagedOlder) {
        const freshIDs = new Set(freshItems.map(function (item) { return item.id; }));
        const olderIDs = new Set(state.olderItems.map(function (item) { return item.id; }));
        // Уже отображенные сообщения не выбрасываем: отсеченные новым окном
        // элементы остаются между ранними страницами и свежим хвостом.
        const retained = state.tailItems.filter(function (item) { return !freshIDs.has(item.id) && !olderIDs.has(item.id); });
        state.tailItems = retained.concat(freshItems);
      } else {
        state.tailItems = freshItems;
        state.olderCursor = history.older || "";
      }
      updateOlderButton();
      const signature = JSON.stringify(history);
      if (signature !== state.feedSignature) {
        state.history = history;
        renderHistory(history);
        state.feedSignature = signature;
      }
      setStatus("");
    } catch (error) {
      if (state.pid === requestedPid && state.key === requestedKey) setStatus(error.message);
    } finally {
      state.loadingFeed = false;
    }
  }

  function updateOlderButton() {
    elements.loadOlder.hidden = !state.olderCursor;
    elements.loadOlder.disabled = state.loadingOlder;
    elements.loadOlder.textContent = state.loadingOlder ? "Загружаю…" : "Загрузить ранние сообщения";
  }

  async function loadOlderHistory() {
    if (state.loadingOlder || !state.olderCursor || state.history === null) return;
    const requestedPid = state.pid;
    const requestedKey = state.key;
    const requestedModeVersion = state.modeVersion;
    const requestToken = ++state.olderRequestSeq;
    state.loadingOlder = true;
    updateOlderButton();
    try {
      const scope = requestedPid !== null ? ("pid=" + requestedPid) : ("key=" + encodeURIComponent(requestedKey));
      const page = await api("/api/feed?" + scope + "&before=" + encodeURIComponent(state.olderCursor));
      if (state.pid !== requestedPid || state.key !== requestedKey || state.modeVersion !== requestedModeVersion || state.olderRequestSeq !== requestToken) return;
      const imageScope = requestedPid !== null ? ("pid=" + requestedPid) : ("key=" + requestedKey);
      tagImageScope(page.items, imageScope);
      const knownIDs = new Set(state.olderItems.concat(state.tailItems).map(function (item) { return item.id; }));
      const freshOlder = (page.items || []).filter(function (item) { return !knownIDs.has(item.id); });
      state.pagedOlder = true;
      const previousHeight = document.documentElement.scrollHeight;
      const previousTop = window.scrollY;
      // Более ранняя страница вставляется перед уже загруженными.
      state.olderItems = freshOlder.concat(state.olderItems);
      state.olderCursor = page.older || "";
      renderHistory(state.history);
      window.requestAnimationFrame(function () {
        if (state.olderRequestSeq !== requestToken) return;
        window.scrollTo(0, previousTop + (document.documentElement.scrollHeight - previousHeight));
      });
    } catch (error) {
      if (state.olderRequestSeq === requestToken) setStatus(error.message);
    } finally {
      // Сбрасывать флаг может только владелец in-flight запроса: запоздалый
      // ответ после смены маршрута не переоткроет кнопку чужого запроса.
      if (state.olderRequestSeq === requestToken) {
        state.loadingOlder = false;
        updateOlderButton();
      }
    }
  }

  elements.loadOlder.addEventListener("click", loadOlderHistory);

  function jobStatusLabel(status) {
    const labels = {running: "Работает", completed: "Завершено", failed: "Ошибка", cancelled: "Остановлено", stopped: "Остановлено", unknown: "Итог неизвестен"};
    return labels[status] || labels.unknown;
  }

  function jobMetrics(job) {
    const parts = [];
    const usage = job.usage || {};
    if (usage.duration_ms > 0) {
      const totalSeconds = Math.floor(usage.duration_ms / 1000);
      const minutes = Math.floor(totalSeconds / 60);
      parts.push(minutes + "m " + (totalSeconds % 60) + "s");
    }
    if (usage.total_tokens > 0) {
      parts.push(usage.total_tokens >= 1000 ? (usage.total_tokens / 1000).toFixed(1) + "k tokens" : usage.total_tokens + " tokens");
    }
    return parts;
  }

  function jobNameLine(name, status) {
    const line = document.createElement("span");
    line.className = "job-name";
    const dot = document.createElement("span");
    dot.className = "status-dot" + (status === "running" || status === "failed" ? " " + status : "");
    dot.setAttribute("aria-hidden", "true");
    const text = document.createElement("span");
    text.className = "job-name-text";
    text.textContent = name;
    line.append(dot, text);
    return line;
  }

  function renderJobDetails() {
    const selectedJob = state.jobs.find(function (job) { return job.id === state.selectedJobID; });
    elements.jobDetails.hidden = !selectedJob;
    elements.jobDetails.replaceChildren();
    if (!selectedJob) return;
    const title = document.createElement("strong");
    title.textContent = selectedJob.name || "Задание";
    const status = document.createElement("p");
    status.textContent = jobStatusLabel(selectedJob.status);
    elements.jobDetails.append(title, status);
    const details = jobMetrics(selectedJob);
    if (selectedJob.lastTool) details.push("Последний инструмент: " + selectedJob.lastTool);
    if (selectedJob.usage && selectedJob.usage.tool_uses > 0) details.push("Вызовов инструментов: " + selectedJob.usage.tool_uses);
    if (selectedJob.note) details.push(selectedJob.note);
    if (!details.length) details.push("Дополнительные метрики не поступали.");
    for (const detail of details) {
      const paragraph = document.createElement("p");
      paragraph.textContent = detail;
      elements.jobDetails.append(paragraph);
    }
  }

  function renderJobs(jobs) {
    state.jobs = jobs;
    const scrollTop = elements.jobsContent.scrollTop;
    const focusedJobID = document.activeElement && document.activeElement.dataset.jobId;
    const agents = jobs.filter(function (job) { return job.type === "local_agent"; });
    const commands = jobs.filter(function (job) { return job.type !== "local_agent"; });
    const runningCount = jobs.filter(function (job) { return job.status === "running"; }).length;
    const failedCount = jobs.filter(function (job) { return job.status === "failed"; }).length;
    elements.jobsButtonLabel.replaceChildren(document.createTextNode(agents.length + " agents"));
    if (commands.length) {
      const backgroundCount = document.createElement("span");
      backgroundCount.className = "jobs-background-count";
      backgroundCount.textContent = " · " + commands.length + " tasks";
      elements.jobsButtonLabel.append(backgroundCount);
    }
    elements.jobsButton.title = "Субагенты: " + agents.length + "; фоновые задания: " + commands.length + "; работают: " + runningCount + "; ошибки: " + failedCount;
    elements.jobsButton.setAttribute("aria-label", elements.jobsButton.title);
    elements.jobsButton.querySelector(".status-dot").className = "status-dot" + (runningCount ? " running" : (failedCount ? " failed" : ""));
    elements.jobsSummary.textContent = agents.length + " agents · нажми на карточку для подробностей";
    elements.agentMap.classList.toggle("empty", agents.length === 0);
    elements.jobsRoot.replaceChildren();
    const root = document.createElement("div");
    root.className = "job-node";
    root.append(jobNameLine(elements.title.textContent || "Текущая сессия", state.busy ? "running" : ""));
    const model = document.createElement("span");
    model.className = "job-status";
    model.textContent = elements.composerModel.textContent || "Модель неизвестна";
    root.append(model);
    elements.jobsRoot.append(root);
    elements.jobsList.replaceChildren();
    elements.backgroundJobsList.replaceChildren();
    elements.backgroundJobs.hidden = commands.length === 0;
    for (const job of jobs) {
      const row = document.createElement("button");
      row.type = "button";
      row.className = "job-node";
      row.dataset.jobId = job.id;
      row.setAttribute("aria-pressed", String(job.id === state.selectedJobID));
      row.title = (job.name || "Задание") + " · " + jobStatusLabel(job.status);
      row.append(jobNameLine(job.name || "Задание", job.status));
      const status = document.createElement("span");
      status.className = "job-status";
      status.textContent = [jobStatusLabel(job.status)].concat(jobMetrics(job)).join(" · ");
      row.append(status);
      row.addEventListener("click", function () {
        state.selectedJobID = job.id;
        for (const card of elements.jobsPanel.querySelectorAll("button[data-job-id]")) card.setAttribute("aria-pressed", String(card.dataset.jobId === job.id));
        renderJobDetails();
        elements.jobDetails.scrollIntoView({block: "nearest"});
      });
      (job.type === "local_agent" ? elements.jobsList : elements.backgroundJobsList).append(row);
      if (focusedJobID === job.id) row.focus({preventScroll: true});
    }
    renderJobDetails();
    elements.jobsContent.scrollTop = scrollTop;
  }

  elements.jobsButton.addEventListener("click", function () {
    elements.permissionPicker.open = false;
    elements.attachmentPicker.open = false;
    renderJobs(state.jobs);
    elements.jobsPanel.showModal();
  });
  elements.jobsClose.addEventListener("click", function () { elements.jobsPanel.close(); });
  elements.jobsPanel.addEventListener("click", function (event) {
    if (event.target !== elements.jobsPanel) return;
    const bounds = elements.jobsPanel.getBoundingClientRect();
    if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) elements.jobsPanel.close();
  });

  function renderHistory(history) {
    if (history.activity) {
      elements.activity.hidden = false;
      elements.activity.textContent = history.activity;
      state.busy = true;
    } else {
      elements.activity.hidden = true;
      elements.activity.textContent = "";
      state.busy = false;
    }
    updateSendButton();
    applyFeedModel(history.model);
    if (!state.changingMode) setPermissionModeLabel(history.permissionMode || "");
    renderJobs(history.jobs || []);
    const initialScroll = state.scrollToBottomOnNextRender;
    elements.scrollControls.hidden = !state.olderItems.length && !state.tailItems.length && !(history.items || []).length;
    const stickToBottom = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 180;
    const pendingSignature = JSON.stringify(history.pending || []);
    const pendingChanged = pendingSignature !== state.pendingSignature;
    const hasNewPending = pendingChanged && (history.pending || []).length > 0;
    if (pendingChanged) {
      elements.pendingArea.replaceChildren();
      for (const pending of history.pending || []) {
        elements.pendingArea.append(pending.kind === "permission" ? buildPermissionCard(pending) : buildQuestionForm(pending));
      }
      state.pendingSignature = pendingSignature;
    }
    const openDetails = new Set(Array.from(elements.feed.querySelectorAll("details[data-item-id][open]")).map(function (details) {
      return details.dataset.itemId;
    }));
    elements.feed.replaceChildren();
    const olderIDs = new Set(state.olderItems.map(function (item) { return item.id; }));
    const visibleItems = state.olderItems.concat(state.tailItems.filter(function (item) { return !olderIDs.has(item.id); }));
    if (!visibleItems.length) {
      const empty = document.createElement("div");
      empty.className = "empty";
      empty.textContent = "История этой сессии пока пуста.";
      elements.feed.append(empty);
    } else {
      let visibleCount = 0;
      for (const item of visibleItems) {
        if (!state.detailed && isServiceBlock(item)) continue;
        visibleCount += 1;
        const feedElement = buildFeedItem(item);
        if (openDetails.has(item.id) && feedElement.tagName === "DETAILS") feedElement.open = true;
        elements.feed.append(feedElement);
      }
      if (visibleCount === 0) {
        const hiddenNote = document.createElement("div");
        hiddenNote.className = "empty";
        hiddenNote.textContent = "Служебные блоки скрыты. Включите «Подробно».";
        elements.feed.append(hiddenNote);
      }
    }
    if (stickToBottom || hasNewPending || initialScroll) {
      state.scrollToBottomOnNextRender = false;
      window.requestAnimationFrame(function () {
        window.scrollTo(0, document.documentElement.scrollHeight);
      });
    }
    positionPermissionModeMenu();
  }

  function buildFeedItem(item) {
    if (item.kind === "permission") return buildPermissionCard(item);
    if (item.kind === "question") return buildAnsweredQuestion(item);
    if (item.kind === "thinking" || item.kind === "tool" || item.kind === "compact") return buildTranscriptDetails(item);
    if (item.kind === "task_result") return buildTaskResultCard(item);
    if (item.kind === "image") return buildImageChip(item);
    return buildMessage(item);
  }

  function imageChipLabel(item) {
    const format = item.imageMediaType && item.imageMediaType.indexOf("/") >= 0
      ? item.imageMediaType.split("/")[1].toUpperCase().replace("JPEG", "JPG")
      : "";
    const dimensions = item.imageWidth && item.imageHeight ? (item.imageWidth + "×" + item.imageHeight) : "";
    if (item.imageName) return [item.imageName, dimensions].filter(Boolean).join(" · ");
    return ["Изображение", format, dimensions].filter(Boolean).join(" · ");
  }

  function buildImageChip(item) {
    const chip = document.createElement("button");
    chip.type = "button";
    chip.className = "image-chip" + (item.role === "user" || item.role === "phone" ? " own" : "");
    chip.title = imageChipLabel(item);
    const icon = document.createElement("span");
    icon.className = "image-chip-icon";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = "▦";
    const label = document.createElement("span");
    label.className = "image-chip-label";
    label.textContent = imageChipLabel(item);
    chip.append(icon, label);
    if (!item.imageId) {
      chip.disabled = true;
      label.textContent += " · недоступно";
      return chip;
    }
    chip.addEventListener("click", function () {
      openImageViewer(item);
    });
    return chip;
  }

  function openImageViewer(item) {
    const scope = item.imageScope || (state.pid !== null ? ("pid=" + state.pid) : (state.key !== null ? ("key=" + state.key) : ""));
    if (!item.imageId || !scope) return;
    elements.imageTitle.textContent = imageChipLabel(item);
    elements.imageError.hidden = true;
    elements.imageView.hidden = false;
    elements.imageView.src = "/api/image?" + scope + "&id=" + encodeURIComponent(item.imageId);
    elements.imagePanel.showModal();
  }

  elements.imageView.addEventListener("error", function () {
    elements.imageView.hidden = true;
    elements.imageError.hidden = false;
  });
  elements.imageClose.addEventListener("click", function () { elements.imagePanel.close(); });
  elements.imagePanel.addEventListener("click", function (event) {
    if (event.target !== elements.imagePanel) return;
    const bounds = elements.imagePanel.getBoundingClientRect();
    if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) elements.imagePanel.close();
  });
  elements.imagePanel.addEventListener("close", function () {
    elements.imageView.removeAttribute("src");
  });

  function buildTranscriptDetails(item) {
    const details = document.createElement("details");
    details.className = "transcript-details " + item.kind;
    details.dataset.itemId = item.id;
    const summary = document.createElement("summary");
    const title = document.createElement("span");
    title.className = "detail-summary-title";
    title.textContent = item.kind === "thinking" ? "Thinking" : (item.title || "Инструмент");
    summary.append(title);
    const time = document.createElement("span");
    time.className = "detail-time";
    time.textContent = formatTime(item.at) || "нет активности";
    summary.append(time);
    details.append(summary);

    const body = document.createElement("div");
    body.className = "detail-body";
    if (item.kind === "thinking" || item.kind === "compact") {
      const detailText = document.createElement("p");
      detailText.className = "detail-text";
      detailText.textContent = item.text;
      body.append(detailText);
    } else {
      if (item.command) appendDetailSection(body, "Вход", item.command);
      if (item.text) appendDetailSection(body, "Результат", item.text);
    }
    details.append(body);
    return details;
  }

  function appendDetailSection(parent, labelText, value) {
    const label = document.createElement("div");
    label.className = "detail-label";
    label.textContent = labelText;
    parent.append(label);
    const content = document.createElement("pre");
    content.className = "detail-code";
    content.textContent = value;
    parent.append(content);
  }

  function buildTaskResultCard(item) {
    const details = document.createElement("details");
    details.className = "transcript-details task-result";
    details.dataset.itemId = item.id;
    const summary = document.createElement("summary");
    const title = document.createElement("span");
    title.className = "detail-summary-title";
    title.textContent = "Задача завершена: " + (item.title || "фоновое задание");
    summary.append(title);
    const time = document.createElement("span");
    time.className = "detail-time";
    time.textContent = formatTime(item.at) || "нет активности";
    summary.append(time);
    details.append(summary);

    const body = document.createElement("div");
    body.className = "detail-body";
    const metrics = jobMetrics({usage: item.usage});
    if (metrics.length) {
      const meta = document.createElement("p");
      meta.className = "task-result-meta";
      meta.textContent = metrics.join(" · ");
      body.append(meta);
    }
    if (item.html) {
      // Сервер уже преобразовал markdown отчета и удалил опасную разметку.
      const report = document.createElement("div");
      report.className = "message-text";
      report.innerHTML = item.html;
      report.querySelectorAll("a").forEach(function (link) {
        link.target = "_blank";
        link.rel = "noopener noreferrer";
      });
      body.append(report);
    } else if (item.text) {
      const report = document.createElement("p");
      report.className = "detail-text";
      report.textContent = item.text;
      body.append(report);
    }
    details.append(body);
    return details;
  }

  function buildMessage(item) {
    const row = document.createElement("article");
    row.className = "message " + (item.role || "assistant");
    const meta = document.createElement("div");
    meta.className = "message-meta";
    const author = item.role === "assistant" ? "Claude" : (item.role === "phone" ? "Телефон / браузер" : "Панель VS Code");
    meta.textContent = author + " · " + (formatTime(item.at) || "нет активности");
    row.append(meta);
    const text = document.createElement("div");
    text.className = "message-text";
    if (item.html) {
      // Сервер уже преобразовал markdown и удалил опасную разметку.
      text.innerHTML = item.html;
      text.querySelectorAll("a").forEach(function (link) {
        link.target = "_blank";
        link.rel = "noopener noreferrer";
      });
    } else {
      text.classList.add("plain");
      text.textContent = item.text;
    }
    row.append(text);
    return row;
  }

  function buildAnsweredQuestion(item) {
    const card = document.createElement("article");
    card.className = "question-card answered";
    const title = document.createElement("h2");
    title.className = "question-title";
    title.textContent = "Вопрос Claude — ответ дан";
    card.append(title);
    for (const currentQuestion of item.questions || []) {
      const fieldset = document.createElement("fieldset");
      fieldset.className = "question-block";
      const legend = document.createElement("legend");
      const header = document.createElement("span");
      header.className = "question-header";
      header.textContent = currentQuestion.header || "Вопрос";
      legend.append(header);
      legend.append(document.createTextNode(currentQuestion.question));
      fieldset.append(legend);

      const answerText = (item.answers && item.answers[currentQuestion.question]) || item.text || "Отвечено";
      const selectedAnswers = answerText ? answerText.split(", ") : [];
      for (const option of currentQuestion.options || []) {
        const label = document.createElement("label");
        label.className = "option";
        const input = document.createElement("input");
        input.type = currentQuestion.multiSelect ? "checkbox" : "radio";
        input.disabled = true;
        input.checked = selectedAnswers.indexOf(option.label) >= 0;
        label.append(input);
        const copy = document.createElement("span");
        const optionLabel = document.createElement("span");
        optionLabel.className = "option-label";
        optionLabel.textContent = option.label;
        copy.append(optionLabel);
        if (option.description) {
          const description = document.createElement("span");
          description.className = "option-description";
          description.textContent = option.description;
          copy.append(description);
        }
        label.append(copy);
        fieldset.append(label);
      }
      const answerLine = document.createElement("div");
      answerLine.className = "answer-line";
      answerLine.append(document.createTextNode("Ответ: "));
      const answer = document.createElement("strong");
      answer.textContent = answerText;
      answerLine.append(answer);
      fieldset.append(answerLine);
      card.append(fieldset);
    }
    return card;
  }

  function buildPermissionCard(item) {
    const pending = !item.answered && !item.text;
    const card = document.createElement("article");
    card.className = "question-card" + (pending ? "" : " answered");
    const title = document.createElement("h2");
    title.className = "question-title";
    title.textContent = pending ? ("Разрешить " + item.title + "?") : ("Разрешение: " + item.title);
    card.append(title);
    const inputText = document.createElement("pre");
    inputText.className = "detail-code permission-input";
    inputText.textContent = item.command || "{}";
    card.append(inputText);
    const status = document.createElement("div");
    status.className = "form-status";
    status.setAttribute("role", "alert");
    if (!pending) {
      status.textContent = item.text || "Ответ дан";
      card.append(status);
      return card;
    }
    const note = document.createElement("p");
    note.className = "permission-note";
    note.textContent = "Только этот запрос. Постоянные правила разрешений не изменяются.";
    card.append(note);
    const actions = document.createElement("div");
    actions.className = "permission-actions";
    for (const choice of [{value: "allow", label: "Разрешить один раз"}, {value: "deny", label: "Отклонить"}]) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = choice.value === "allow" ? "primary-button" : "icon-button";
      button.textContent = choice.label;
      button.addEventListener("click", async function () {
        const processID = state.pid;
        if (processID === null) return;
        const buttons = Array.from(actions.querySelectorAll("button"));
        for (const actionButton of buttons) actionButton.disabled = true;
        status.textContent = "Отправляю ответ…";
        try {
          await api("/api/permission", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({pid: processID, requestId: item.requestId, behavior: choice.value})
          });
          if (state.pid !== processID) return;
          state.feedSignature = "";
          refreshFeed();
        } catch (error) {
          status.textContent = error.message;
          for (const actionButton of buttons) actionButton.disabled = false;
        }
      });
      actions.append(button);
    }
    card.append(actions, status);
    return card;
  }

  function buildQuestionForm(item) {
    const form = document.createElement("form");
    form.className = "question-card";
    const title = document.createElement("h2");
    title.className = "question-title";
    title.textContent = "Claude ждет ответа";
    form.append(title);

    for (let questionIndex = 0; questionIndex < item.questions.length; questionIndex++) {
      const currentQuestion = item.questions[questionIndex];
      const fieldset = document.createElement("fieldset");
      fieldset.className = "question-block";
      const legend = document.createElement("legend");
      const header = document.createElement("span");
      header.className = "question-header";
      header.textContent = currentQuestion.header || "Вопрос";
      legend.append(header);
      legend.append(document.createTextNode(currentQuestion.question));
      fieldset.append(legend);

      for (const option of currentQuestion.options) {
        const label = document.createElement("label");
        label.className = "option";
        const input = document.createElement("input");
        input.type = currentQuestion.multiSelect ? "checkbox" : "radio";
        input.name = "question-" + questionIndex;
        input.value = option.label;
        label.append(input);
        const copy = document.createElement("span");
        const optionLabel = document.createElement("span");
        optionLabel.className = "option-label";
        optionLabel.textContent = option.label;
        copy.append(optionLabel);
        if (option.description) {
          const description = document.createElement("span");
          description.className = "option-description";
          description.textContent = option.description;
          copy.append(description);
        }
        label.append(copy);
        fieldset.append(label);
        input.addEventListener("change", function () {
          const custom = form.querySelector('input[name="custom-' + questionIndex + '"]');
          if (custom) custom.value = "";
        });
      }

      if (!currentQuestion.multiSelect) {
        const custom = document.createElement("input");
        custom.className = "custom-answer";
        custom.name = "custom-" + questionIndex;
        custom.type = "text";
        custom.placeholder = "Другой ответ…";
        custom.setAttribute("aria-label", "Другой ответ: " + currentQuestion.question);
        custom.addEventListener("input", function () {
          const selected = form.querySelectorAll('input[name="question-' + questionIndex + '"]:checked');
          selected.forEach(function (input) { input.checked = false; });
        });
        fieldset.append(custom);
      }
      form.append(fieldset);
    }

    const submit = document.createElement("button");
    submit.className = "primary-button";
    submit.type = "submit";
    submit.textContent = "Ответить";
    form.append(submit);
    const status = document.createElement("div");
    status.className = "form-status";
    status.setAttribute("role", "alert");
    form.append(status);

    form.addEventListener("submit", async function (event) {
      event.preventDefault();
      const answers = {};
      for (let questionIndex = 0; questionIndex < item.questions.length; questionIndex++) {
        const currentQuestion = item.questions[questionIndex];
        const custom = form.querySelector('input[name="custom-' + questionIndex + '"]');
        const customAnswer = custom ? custom.value.trim() : "";
        const selected = Array.from(form.querySelectorAll('input[name="question-' + questionIndex + '"]:checked')).map(function (input) {
          return input.value;
        });
        const answer = customAnswer || selected.join(", ");
        if (!answer) {
          status.textContent = "Ответьте на каждый вопрос.";
          return;
        }
        answers[currentQuestion.question] = answer;
      }
      submit.disabled = true;
      status.textContent = "";
      try {
        await api("/api/answer", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ pid: state.pid, requestId: item.requestId, answers: answers })
        });
        state.feedSignature = "";
        refreshFeed();
      } catch (error) {
        status.textContent = error.message;
        submit.disabled = false;
      }
    });
    return form;
  }

  function formatAttachmentSize(bytes) {
    if (bytes < 1024 * 1024) return Math.max(1, Math.round(bytes / 1024)) + " КБ";
    return (bytes / (1024 * 1024)).toFixed(1) + " МБ";
  }

  function renderAttachmentList() {
    elements.attachmentList.replaceChildren();
    state.attachments.forEach(function (attachment, attachmentIndex) {
      const chip = document.createElement("span");
      chip.className = "attachment-chip";
      const name = document.createElement("span");
      name.className = "attachment-name";
      name.textContent = attachment.file.name;
      name.title = attachment.file.name;
      chip.append(name);
      const size = document.createElement("span");
      size.textContent = formatAttachmentSize(attachment.file.size);
      chip.append(size);
      const remove = document.createElement("button");
      remove.className = "attachment-remove";
      remove.type = "button";
      remove.textContent = "×";
      remove.setAttribute("aria-label", "Убрать " + attachment.file.name);
      remove.addEventListener("click", function () {
        state.attachments.splice(attachmentIndex, 1);
        renderAttachmentList();
      });
      chip.append(remove);
      elements.attachmentList.append(chip);
    });
    updateSendButton();
  }

  function updateSendButton() {
    const hasText = elements.messageInput.value.trim() !== "";
    const hasAttachment = state.attachments.length > 0;
    const ready = hasText || hasAttachment;
    const stop = state.busy && !ready;
    elements.sendButton.classList.toggle("ready", ready);
    elements.sendButton.classList.toggle("stop", stop);
    elements.sendButton.textContent = stop ? "" : "↑";
    elements.sendButton.setAttribute("aria-label", stop ? "Остановить" : "Отправить");
  }

  async function stopSession() {
    if (state.pid === null) return;
    elements.sendButton.disabled = true;
    setStatus("");
    try {
      await api("/api/stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pid: state.pid })
      });
    } catch (error) {
      setStatus(error.message);
    } finally {
      elements.sendButton.disabled = false;
      updateSendButton();
    }
  }

  function addAttachments(fileList) {
    let totalBytes = state.attachments.reduce(function (total, attachment) { return total + attachment.file.size; }, 0);
    for (const file of Array.from(fileList)) {
      if (state.attachments.length >= maxAttachments) {
        setStatus("Не больше " + maxAttachments + " вложений за одно сообщение.");
        break;
      }
      if (file.size > maxAttachmentBytes) {
        setStatus(file.name + ": размер больше 10 МБ.");
        continue;
      }
      if (totalBytes + file.size > maxTotalAttachmentBytes) {
        setStatus("Общий размер вложений не больше 20 МБ.");
        continue;
      }
      state.attachments.push({ file: file });
      totalBytes += file.size;
    }
    renderAttachmentList();
  }

  function fileToAttachment(file) {
    return new Promise(function (resolve, reject) {
      const reader = new FileReader();
      reader.onload = function () {
        const result = String(reader.result || "");
        const separatorIndex = result.indexOf(",");
        if (separatorIndex < 0) {
          reject(new Error("Не удалось прочитать " + file.name));
          return;
        }
        resolve({
          name: file.name,
          mediaType: file.type || "application/octet-stream",
          data: result.slice(separatorIndex + 1)
        });
      };
      reader.onerror = function () { reject(new Error("Не удалось прочитать " + file.name)); };
      reader.readAsDataURL(file);
    });
  }

  async function selectedAttachmentsPayload() {
    const payload = [];
    for (const attachment of state.attachments) payload.push(await fileToAttachment(attachment.file));
    return payload;
  }

  function openFileChooser(input) {
    elements.attachmentPicker.open = false;
    input.click();
  }

  elements.fileButton.addEventListener("click", function () { openFileChooser(elements.fileInput); });
  elements.imageButton.addEventListener("click", function () { openFileChooser(elements.imageInput); });
  elements.photoButton.addEventListener("click", function () { openFileChooser(elements.photoInput); });
  for (const input of [elements.fileInput, elements.imageInput, elements.photoInput]) {
    input.addEventListener("change", function (event) {
      addAttachments(event.target.files);
      event.target.value = "";
    });
  }

  elements.scrollTop.addEventListener("click", function () {
    window.scrollTo({ top: 0, behavior: "smooth" });
  });
  elements.scrollBottom.addEventListener("click", function () {
    window.scrollTo({ top: document.documentElement.scrollHeight, behavior: "smooth" });
  });

  elements.back.addEventListener("click", function () {
    window.location.hash = "";
  });
  document.addEventListener("click", function (event) {
    if (!elements.sessionMenu.contains(event.target)) elements.sessionMenu.open = false;
    if (!elements.permissionPicker.contains(event.target)) elements.permissionPicker.open = false;
  });
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && elements.permissionPicker.open) {
      event.preventDefault();
      elements.permissionPicker.open = false;
      elements.permissionModeButton.focus();
    }
  });
  elements.detailToggle.addEventListener("click", function () {
    state.detailed = !state.detailed;
    writeDetailedMode(state.detailed);
    updateDetailToggle();
    elements.sessionMenu.open = false;
    if (state.history) renderHistory(state.history);
  });
  const permissionModes = [
    {value: "manual", label: "Manual", description: "Запрашивать разрешение на действия.", icon: "M8 13V5a2 2 0 0 1 4 0v6-7a2 2 0 0 1 4 0v7-4a2 2 0 0 1 4 0v8c0 5-3 7-7 7-3 0-5-2-7-5l-3-4a2 2 0 0 1 3-2l2 2"},
    {value: "acceptEdits", label: "Edit automatically", description: "Принимать правки файлов. Команды могут требовать разрешения.", icon: "m8 7-5 5 5 5m8-10 5 5-5 5m-3-14-2 18"},
    {value: "plan", label: "Plan", description: "Исследовать задачу и составлять план без правок.", icon: "M5 3h14v18H5zM8 7h8M8 11h8M8 15h5"},
    {value: "auto", label: "Auto", description: "Переключение через Bridge пока недоступно.", icon: "m13 2-10 12h7l-1 8 12-12h-8z"},
    {value: "bypassPermissions", label: "Bypass permissions", description: "Без проверок разрешений. Здесь только отображение режима.", icon: "M3 6h18M3 12h18M3 18h18M7 3v6M17 9v6M9 15v6"}
  ];

  function permissionModeInfo(mode) {
    return permissionModes.find(function (choice) { return choice.value === mode; }) || {
      value: mode, label: mode === "dontAsk" ? "Don't ask" : (mode === "default" ? "Manual (default)" : (mode || "Режим неизвестен")),
      description: "Только отображение текущего режима.", icon: "M12 4v10M12 18v2"
    };
  }

  function permissionModeIcon(mode) {
    const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    icon.setAttribute("viewBox", "0 0 24 24");
    icon.setAttribute("fill", "none");
    icon.setAttribute("stroke", "currentColor");
    icon.setAttribute("stroke-width", "1.5");
    icon.setAttribute("stroke-linecap", "round");
    icon.setAttribute("stroke-linejoin", "round");
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", permissionModeInfo(mode).icon);
    icon.append(path);
    return icon;
  }

  function renderPermissionModeMenu() {
    const choices = permissionModes.slice();
    if (state.permissionMode && !choices.some(function (choice) { return choice.value === state.permissionMode; })) choices.push(permissionModeInfo(state.permissionMode));
    for (const obsolete of elements.permissionModeOptions.querySelectorAll("button[data-mode]")) {
      if (!choices.some(function (choice) { return choice.value === obsolete.dataset.mode; })) obsolete.remove();
    }
    for (const choice of choices) {
      let option = Array.from(elements.permissionModeOptions.children).find(function (button) { return button.dataset.mode === choice.value; });
      if (!option) {
        option = document.createElement("button");
        option.type = "button";
        option.className = "mode-option";
        option.dataset.mode = choice.value;
        option.setAttribute("role", "menuitemradio");
        const icon = document.createElement("span");
        icon.className = "mode-icon";
        icon.setAttribute("aria-hidden", "true");
        icon.append(permissionModeIcon(choice.value));
        const copy = document.createElement("span");
        copy.className = "mode-option-copy";
        copy.textContent = choice.label;
        const description = document.createElement("small");
        description.textContent = choice.description;
        copy.append(description);
        const check = document.createElement("span");
        check.className = "mode-check";
        check.setAttribute("aria-hidden", "true");
        option.append(icon, copy, check);
        option.addEventListener("click", function () {
          elements.permissionPicker.open = false;
          elements.permissionModeButton.focus();
          if (choice.value === state.permissionMode) return;
          elements.permissionMode.value = choice.value;
          elements.permissionMode.dispatchEvent(new Event("change"));
        });
        elements.permissionModeOptions.append(option);
      }
      option.disabled = state.changingMode || !["manual", "plan", "acceptEdits"].includes(choice.value);
      const selected = choice.value === state.permissionMode;
      option.setAttribute("aria-checked", String(selected));
      option.querySelector(".mode-check").textContent = selected ? "✓" : "";
    }
    elements.permissionModeButton.setAttribute("aria-disabled", String(state.changingMode));
  }

  function positionPermissionModeMenu() {
    if (!elements.permissionPicker.open) return;
    const availableAbove = elements.permissionModeButton.getBoundingClientRect().top - 20;
    elements.permissionModeMenu.style.maxHeight = Math.max(40, Math.min(window.innerHeight * .65, availableAbove)) + "px";
  }

  window.addEventListener("resize", positionPermissionModeMenu);
  window.addEventListener("scroll", positionPermissionModeMenu, {passive: true});
  elements.permissionModeButton.addEventListener("click", function (event) {
    if (state.changingMode) event.preventDefault();
  });
  elements.permissionPicker.addEventListener("toggle", function () {
    elements.permissionModeButton.setAttribute("aria-expanded", String(elements.permissionPicker.open));
    if (elements.permissionPicker.open) {
      elements.attachmentPicker.open = false;
      positionPermissionModeMenu();
    }
  });
  elements.permissionPicker.addEventListener("keydown", function (event) {
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key) || state.changingMode) return;
    event.preventDefault();
    elements.permissionPicker.open = true;
    positionPermissionModeMenu();
    const options = Array.from(elements.permissionModeOptions.querySelectorAll("button:not(:disabled)"));
    if (!options.length) return;
    const currentIndex = options.indexOf(document.activeElement);
    let nextIndex = event.key === "ArrowUp" ? (currentIndex <= 0 ? options.length - 1 : currentIndex - 1) : (currentIndex + 1) % options.length;
    if (event.key === "Home") nextIndex = 0;
    if (event.key === "End") nextIndex = options.length - 1;
    options[nextIndex].focus();
  });

  function setPermissionModeLabel(mode) {
    state.permissionMode = mode;
    const info = permissionModeInfo(mode);
    let selectedOption = Array.from(elements.permissionMode.options).find(function (option) { return option.value === mode; });
    if (!selectedOption) {
      selectedOption = document.createElement("option");
      selectedOption.value = mode;
      selectedOption.textContent = info.label;
      selectedOption.disabled = true;
      elements.permissionMode.append(selectedOption);
    }
    elements.permissionMode.value = mode;
    elements.permissionModeButton.title = "Режим сессии: " + info.label;
    elements.permissionModeLabel.textContent = info.label;
    elements.permissionModeIcon.replaceChildren(permissionModeIcon(mode));
    renderPermissionModeMenu();
  }

  elements.permissionMode.addEventListener("change", async function () {
    const processID = state.pid;
    const nextMode = elements.permissionMode.value;
    const previousMode = state.permissionMode;
    if (processID === null || state.changingMode) return;
    if (nextMode === "acceptEdits" && !window.confirm("Разрешить сессии автоматически принимать правки файлов? Команды по-прежнему могут требовать подтверждения.")) {
      setPermissionModeLabel(previousMode);
      return;
    }
    state.changingMode = true;
    const modeVersion = ++state.modeVersion;
    elements.permissionMode.disabled = true;
    renderPermissionModeMenu();
    setStatus("");
    try {
      const payload = await api("/api/mode", {
        method: "POST",
        headers: {"Content-Type": "application/json"},
        body: JSON.stringify({pid: processID, mode: nextMode})
      });
      if (state.pid !== processID || state.modeVersion !== modeVersion) return;
      setPermissionModeLabel(payload.mode);
    } catch (error) {
      if (state.pid !== processID || state.modeVersion !== modeVersion) return;
      setPermissionModeLabel(previousMode);
      setStatus(error.message);
    } finally {
      if (state.pid === processID && state.modeVersion === modeVersion) {
        state.modeVersion++;
        state.changingMode = false;
        elements.permissionMode.disabled = false;
        renderPermissionModeMenu();
        state.feedSignature = "";
        refreshFeed();
      }
    }
  });

  function setComposerModelLabel(label) {
    const text = label || "Модель";
    elements.composerModel.textContent = text;
    elements.composerModel.title = text;
  }

  function displayNameMatches(displayName, modelID) {
    const name = (displayName || "").trim();
    if (!name || !modelID) return false;
    if (name.toLowerCase() === modelID.toLowerCase()) return true;
    if (!name.toLowerCase().startsWith(modelID.toLowerCase())) return false;
    const nextCharacter = name.slice(modelID.length, modelID.length + 1);
    return nextCharacter !== "" && !/[A-Za-z0-9._\-\[\]]/.test(nextCharacter);
  }

  function labelForModel(modelID) {
    if (!modelID || modelID === "default") return "По умолчанию";
    const matched = (state.catalog || []).find(function (modelOption) {
      return modelOption.value === modelID || modelOption.resolvedModel === modelID || displayNameMatches(modelOption.displayName, modelID);
    });
    if (matched) return matched.displayName || matched.value;
    const separator = modelID.lastIndexOf("--");
    if (separator >= 0 && separator + 2 < modelID.length) return modelID.slice(separator + 2);
    return modelID;
  }

  function applyFeedModel(modelID) {
    if (!modelID || Date.now() < state.modelHoldUntil) return;
    state.selectedModel = modelID;
    setComposerModelLabel(labelForModel(modelID));
  }

  async function refreshComposerModel() {
    const processID = state.pid;
    if (processID === null) {
      setComposerModelLabel("Модель");
      return;
    }
    try {
      const payload = await api("/api/models?pid=" + encodeURIComponent(processID));
      if (state.pid !== processID) return;
      state.catalog = payload.models || [];
      state.selectedModel = payload.current || "";
      const current = state.catalog.find(function (modelOption) {
        return modelIsCurrent(modelOption, payload.current);
      });
      setComposerModelLabel(current ? (current.displayName || current.value) : labelForModel(payload.current));
    } catch (error) {
      if (state.pid === processID && elements.composerModel.textContent === "Модель") {
        setComposerModelLabel("Модель");
      }
    }
  }

  function closeModelSheet() {
    elements.modelSheet.hidden = true;
    elements.modelList.replaceChildren();
  }

  function modelIsCurrent(model, currentModel) {
    if (!currentModel) return false;
    return currentModel === model.value || currentModel === model.resolvedModel;
  }

  function renderModelList(payload) {
    elements.modelList.replaceChildren();
    const models = payload.models || [];
    if (!models.length) {
      elements.modelNote.textContent = "Сессия не вернула модели.";
      return;
    }
    const currentLabel = models.find(function (model) { return modelIsCurrent(model, payload.current); });
    elements.modelNote.textContent = currentLabel
      ? ("Сейчас: " + (currentLabel.displayName || currentLabel.value))
      : "Выберите модель для этой сессии.";
    for (const model of models) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "model-option";
      button.disabled = !!model.disabled;
      const title = document.createElement("strong");
      title.textContent = model.displayName || model.value;
      const detail = document.createElement("span");
      detail.textContent = model.description || model.value;
      button.append(title, detail);
      if (modelIsCurrent(model, payload.current)) {
        button.classList.add("model-current");
        button.setAttribute("aria-current", "true");
      }
      button.addEventListener("click", function () {
        chooseModel(model.value, model.displayName || model.value);
      });
      elements.modelList.append(button);
    }
  }

  async function openModelSheet() {
    if (state.pid === null) return;
    elements.sessionMenu.open = false;
    elements.modelSheet.hidden = false;
    elements.modelNote.textContent = "Запрашиваю список…";
    elements.modelList.replaceChildren();
    elements.modelDefault.disabled = true;
    try {
      const payload = await api("/api/models?pid=" + encodeURIComponent(state.pid));
      state.catalog = payload.models || [];
      renderModelList(payload);
      elements.modelDefault.disabled = false;
    } catch (error) {
      elements.modelNote.textContent = error.message;
    }
  }

  async function chooseModel(modelName, label) {
    if (state.pid === null) return;
    const optionButtons = Array.from(elements.modelList.querySelectorAll("button"));
    const enabledButtons = optionButtons.filter(function (button) { return !button.disabled; });
    elements.modelDefault.disabled = true;
    for (const button of optionButtons) button.disabled = true;
    elements.modelNote.textContent = "Переключаю…";
    setStatus("");
    try {
      await api("/api/model", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pid: state.pid, model: modelName })
      });
      closeModelSheet();
      state.selectedModel = modelName;
      state.modelHoldUntil = Date.now() + 4000;
      setComposerModelLabel(modelName === "default" ? "По умолчанию" : label);
      setStatus(modelName === "default" ? "Модель сессии сброшена." : ("Модель: " + label));
    } catch (error) {
      elements.modelNote.textContent = error.message;
      elements.modelDefault.disabled = false;
      for (const button of enabledButtons) button.disabled = false;
    }
  }

  elements.modelButton.addEventListener("click", function () {
    openModelSheet();
  });
  elements.composerModel.addEventListener("click", function () {
    openModelSheet();
  });
  elements.modelDefault.addEventListener("click", function () {
    chooseModel("default", "по умолчанию");
  });
  elements.modelClose.addEventListener("click", closeModelSheet);
  elements.modelSheet.addEventListener("click", function (event) {
    if (event.target === elements.modelSheet) closeModelSheet();
  });
  elements.rename.addEventListener("click", async function () {
    if (state.pid === null) return;
    const requestedTitle = window.prompt("Новое название сессии", elements.title.textContent);
    if (requestedTitle === null) return;
    const title = requestedTitle.trim();
    if (!title) {
      setStatus("Введите название сессии.");
      return;
    }
    if (title === elements.title.textContent) return;
    elements.sessionMenu.open = false;
    elements.rename.disabled = true;
    setStatus("");
    try {
      await api("/api/rename", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pid: state.pid, title: title })
      });
      elements.title.textContent = title;
    } catch (error) {
      setStatus(error.message);
    } finally {
      elements.rename.disabled = false;
    }
  });
  elements.composer.addEventListener("submit", async function (event) {
    event.preventDefault();
    const text = elements.messageInput.value.trim();
    if ((!text && !state.attachments.length) || state.pid === null) return;
    elements.sendButton.disabled = true;
    setStatus("");
    try {
      const attachments = await selectedAttachmentsPayload();
      await api("/api/send", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pid: state.pid, text: text, attachments: attachments })
      });
      elements.messageInput.value = "";
      state.attachments = [];
      renderAttachmentList();
      state.feedSignature = "";
      refreshFeed();
    } catch (error) {
      setStatus(error.message);
    } finally {
      elements.sendButton.disabled = false;
      elements.messageInput.focus();
    }
  });
  elements.sendButton.addEventListener("click", function (event) {
    if (!elements.sendButton.classList.contains("stop")) return;
    event.preventDefault();
    stopSession();
  });
  elements.messageInput.addEventListener("input", updateSendButton);
  elements.messageInput.addEventListener("keydown", function (event) {
    if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      elements.composer.requestSubmit();
    }
  });
  window.addEventListener("hashchange", route);
  window.setInterval(function () {
    if (document.hidden) return;
    if (state.pid === null && state.key === null) refreshSessions(); else refreshFeed();
  }, 2500);

  cleanAccessKeyFromUrl();
  route();
})();
</script>
</body>
</html>`
