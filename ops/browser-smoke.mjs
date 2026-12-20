import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readFile, writeFile } from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const repositoryRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const source = await readFile(path.join(repositoryRoot, 'cmd/web/page.go'), 'utf8');
const pageHTML = source.slice(source.indexOf('`') + 1, source.lastIndexOf('`'));
new vm.Script(pageHTML.match(/<script>([\s\S]*?)<\/script>/)[1]);

const testRoot = process.env.BRIDGE_TEST_TEMP || path.join(os.tmpdir(), 'claude-bridge-smoke');
await mkdir(testRoot, { recursive: true });
const browserProfile = await mkdtemp(path.join(testRoot, 'bridge-ui-'));
const permissionRequests = [];
const modeRequests = [];
const unsafeText = '<img src=x onerror="window.fixtureInjection=true">';
function permissionFixture(requestID) {
  return {id: requestID, kind: 'permission', title: 'Skill', requestId: requestID, toolUseId: requestID + '-tool', command: JSON.stringify({skill: unsafeText}), at: 1000};
}
function agentFixture(jobID, jobName, status, extra) {
  return Object.assign({id: jobID, name: jobName, type: 'local_agent', status: status}, extra || {});
}
const agentJobs = [
  agentFixture('agent-running', 'Проверка кода ' + unsafeText, 'running', {
    lastTool: 'Read', note: 'тестовая заметка',
    usage: {duration_ms: 65000, total_tokens: 1500, tool_uses: 7}
  }),
  agentFixture('agent-completed', 'Завершенная проверка', 'completed')
];
for (let fillerIndex = 1; fillerIndex <= 10; fillerIndex++) {
  agentJobs.push(agentFixture('agent-fill-' + fillerIndex, 'Фоновый агент ' + fillerIndex, 'completed'));
}
const backgroundJobs = [
  {id: 'shell-failed', name: 'Фоновая команда', type: 'local_bash', status: 'failed'},
  {id: 'shell-done', name: 'Архивация', type: 'local_bash', status: 'completed'}
];
const smokeImageBase64 = 'iVBORw0KGgoAAAANSUhEUgAAAAYAAAAECAIAAAAiZtkUAAAAEUlEQVR4nGM4EWWEhhjIFQIAydgf4YSaxmUAAAAASUVORK5CYII=';
const archiveKeyFixture = 'arch-' + 'a'.repeat(64);
const feed = {
  items: [
    {id: 'event-1', kind: 'message', role: 'user', text: 'И еще хотелось бы картинки', at: 1000},
    {id: 'event-2', kind: 'image', role: 'user', imageId: '0123456789abcdef', imageMediaType: 'image/png', imageWidth: 6, imageHeight: 4, imageName: '45.png', at: 1000},
    {id: 'event-3', kind: 'image', role: 'user', imageId: 'fedcba9876543210', imageMediaType: 'image/png', imageWidth: 6, imageHeight: 4, at: 1000},
    {id: 'event-4', kind: 'task_result', role: 'user', title: 'Разбор транскрипта ' + unsafeText, html: '<p><strong>Отчет</strong> по задаче</p>', text: '**Отчет** по задаче', taskId: 'a86ee3ac65487df86', usage: {duration_ms: 192643, total_tokens: 30601, tool_uses: 6}, at: 1000}
  ],
  pending: [permissionFixture('smoke-allow')], activity: 'Работает…',
  model: 'smoke-model', permissionMode: 'plan',
  jobs: agentJobs.concat(backgroundJobs),
  older: '77'
};
const liveOlderPage = {
  items: [{id: 'tr-10-1', kind: 'message', role: 'user', text: 'Ранняя живая реплика', at: 500}],
  pending: [], older: ''
};
const archiveFeed = {
  items: [
    {id: 'tr-200-1', kind: 'message', role: 'user', text: 'Архивное сообщение', html: '<p>Архивное сообщение</p>', at: 1000},
    {id: 'tr-260-1', kind: 'image', role: 'user', imageId: 'aaaa1111bbbb2222', imageMediaType: 'image/png', imageWidth: 6, imageHeight: 4, imageName: 'screen.png', at: 1000},
    {id: 'tr-300-1', kind: 'tool', title: 'Bash ls', command: 'ls -la', at: 1050},
    {id: 'tr-320-1', kind: 'task_result', role: 'user', title: 'Архивная задача', html: '<p><strong>Итог</strong> архива</p>', text: '**Итог** архива', taskId: 'a86ee3ac65487df86', usage: {duration_ms: 5000, total_tokens: 100, tool_uses: 1}, at: 1100}
  ],
  pending: [], readOnly: true, older: '123', dialogAt: 1100, lastActivity: 1100
};
const archiveOlderPage = {
  items: [{id: 'tr-100-1', kind: 'message', role: 'user', text: 'Среднее архивное сообщение', html: '<p>Среднее архивное сообщение</p>', at: 500}],
  pending: [], readOnly: true, older: '45'
};
const archiveOldestPage = {
  items: [{id: 'tr-20-1', kind: 'message', role: 'user', text: 'Самое раннее сообщение', html: '<p>Самое раннее сообщение</p>', at: 100}],
  pending: [], readOnly: true, older: ''
};
let failModeRequests = false;
let unexpectedRequest = '';
let holdOlderRequests = false;
const heldOlderResponses = [];
const server = http.createServer(async (request, response) => {
  const requestURL = new URL(request.url, 'http://127.0.0.1');
  response.setHeader('Content-Type', 'application/json; charset=utf-8');
  if (requestURL.pathname === '/') {
    response.setHeader('Content-Type', 'text/html; charset=utf-8');
    response.end(pageHTML);
    return;
  }
  if (requestURL.pathname === '/favicon.ico') { response.end('{}'); return; }
  if (requestURL.pathname === '/manifest.webmanifest') {
    response.setHeader('Content-Type', 'application/manifest+json; charset=utf-8');
    response.end('{"name":"Claude Bridge","short_name":"Bridge","start_url":"/","display":"standalone"}');
    return;
  }
  if (requestURL.pathname === '/icon-192.png' || requestURL.pathname === '/icon-512.png') {
    response.setHeader('Content-Type', 'image/png');
    response.end(Buffer.from(smokeImageBase64, 'base64'));
    return;
  }
  if (requestURL.pathname === '/api/sessions') {
    response.end(JSON.stringify([
      {pid: 32120, name: 'Тестовая сессия', cwd: 'C:/test/bridge', status: 'live'},
      {key: archiveKeyFixture, sessionId: 'smoke-saved-1', name: 'Старый диалог', cwd: 'C:/test/bridge-old', project: 'bridge-old', dialogAt: 2000, status: 'history'}
    ])); return;
  }
  if (requestURL.pathname === '/api/feed') {
    const feedKey = requestURL.searchParams.get('key');
    const beforeCursor = requestURL.searchParams.get('before');
    if (feedKey === archiveKeyFixture) {
      if (beforeCursor === '123') {
        if (holdOlderRequests) { heldOlderResponses.push(response); return; }
        response.end(JSON.stringify(archiveOlderPage)); return;
      }
      if (beforeCursor === '45') { response.end(JSON.stringify(archiveOldestPage)); return; }
      response.end(JSON.stringify(archiveFeed)); return;
    }
    if (beforeCursor === '77') { response.end(JSON.stringify(liveOlderPage)); return; }
    response.end(JSON.stringify(feed)); return;
  }
  if (requestURL.pathname === '/api/image') {
    const imageScopeOk = (requestURL.searchParams.get('pid') === '32120' && requestURL.searchParams.get('id') === '0123456789abcdef')
      || (requestURL.searchParams.get('key') === archiveKeyFixture && requestURL.searchParams.get('id') === 'aaaa1111bbbb2222');
    if (imageScopeOk) {
      response.setHeader('Content-Type', 'image/png');
      response.end(Buffer.from(smokeImageBase64, 'base64'));
      return;
    }
    response.writeHead(404); response.end('{}'); return;
  }
  if (requestURL.pathname === '/api/models') {
    response.end(JSON.stringify({models: [{value: 'smoke-model', displayName: 'Smoke Model'}], current: 'smoke-model'})); return;
  }
  let requestText = '';
  for await (const chunk of request) requestText += chunk;
  const body = requestText ? JSON.parse(requestText) : {};
  if (requestURL.pathname === '/api/permission' && request.method === 'POST') {
    permissionRequests.push(body);
    feed.pending = feed.pending.filter(pending => pending.requestId !== body.requestId);
    response.end(JSON.stringify({ok: true})); return;
  }
  if (requestURL.pathname === '/api/mode' && request.method === 'POST') {
    modeRequests.push(body);
    if (failModeRequests) {
      response.writeHead(500);
      response.end(JSON.stringify({error: 'smoke mode failure'}));
      return;
    }
    feed.permissionMode = body.mode;
    response.end(JSON.stringify({ok: true, mode: body.mode})); return;
  }
  unexpectedRequest = request.method + ' ' + requestURL.pathname;
  response.writeHead(400); response.end('{}');
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = 'http://127.0.0.1:' + server.address().port;
let browser;
let socket;
try {
  const defaultChromePath = process.platform === 'win32'
    ? 'C:/Program Files/Google/Chrome/Application/chrome.exe'
    : process.platform === 'darwin'
      ? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
      : 'google-chrome';
  const browserEndpoint = await new Promise((resolve, reject) => {
    browser = spawn(process.env.CHROME_PATH || defaultChromePath, [
      '--headless=new', '--disable-gpu', '--no-first-run', '--remote-debugging-port=0', '--user-data-dir=' + browserProfile, 'about:blank'
    ], {stdio: ['ignore', 'ignore', 'pipe']});
    const timer = setTimeout(() => reject(new Error('Chrome startup timeout')), 15000);
    browser.on('error', reject);
    browser.once('exit', () => reject(new Error('Chrome exited before ready')));
    browser.stderr.on('data', chunk => {
      const match = chunk.toString().match(/DevTools listening on (ws:\/\/[^\s]+)/);
      if (match) { clearTimeout(timer); resolve(match[1]); }
    });
  });
  const endpoint = new URL(browserEndpoint);
  const targets = await (await fetch('http://' + endpoint.host + '/json/list')).json();
  const pageTarget = targets.find(target => target.type === 'page');
  socket = new WebSocket(pageTarget.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { socket.addEventListener('open', resolve, {once: true}); socket.addEventListener('error', reject, {once: true}); });
  let nextID = 0;
  const pendingCommands = new Map();
  socket.addEventListener('message', event => {
    const message = JSON.parse(event.data);
    const callback = pendingCommands.get(message.id);
    if (!callback) return;
    pendingCommands.delete(message.id);
    callback(message);
  });
  function cdp(method, parameters = {}) {
    const commandID = ++nextID;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {pendingCommands.delete(commandID); reject(new Error(method + ' timeout'));}, 15000);
      pendingCommands.set(commandID, message => {
        clearTimeout(timer);
        if (message.error) reject(new Error(JSON.stringify(message.error)));
        else resolve(message.result);
      });
      socket.send(JSON.stringify({id: commandID, method, params: parameters}));
    });
  }
  async function evaluate(expression) {
    const result = await cdp('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
    if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  }
  async function until(expression) {
    const deadline = Date.now() + 12000;
    while (Date.now() < deadline) {
      if (await evaluate(expression)) return;
      await new Promise(resolve => setTimeout(resolve, 60));
    }
    throw new Error('UI condition timeout: ' + expression);
  }
  async function pressEscape() {
    await cdp('Input.dispatchKeyEvent', {type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27, nativeVirtualKeyCode: 27});
    await cdp('Input.dispatchKeyEvent', {type: 'keyUp', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27, nativeVirtualKeyCode: 27});
  }
  async function screenshot(fileName) {
    const capture = await cdp('Page.captureScreenshot', {format: 'png'});
    await writeFile(path.join(testRoot, fileName), Buffer.from(capture.data, 'base64'));
  }
  function openPicker() {
    return evaluate('document.getElementById("permissionModeButton").click()');
  }
  function clickModeButton(mode) {
    return evaluate('document.querySelector("#permissionModeOptions button[data-mode=\\"' + mode + '\\"]").click()');
  }

  await cdp('Emulation.setDeviceMetricsOverride', {width: 390, height: 844, deviceScaleFactor: 1, mobile: true});
  await cdp('Page.navigate', {url: origin + '/#pid=32120'});
  await until('document.querySelectorAll("#pendingArea button").length === 2 && !!document.getElementById("jobsButton")');
  assert.equal(await evaluate('!!document.querySelector(\'link[rel=manifest][href="/manifest.webmanifest"]\')'), true);
  assert.equal(await evaluate('document.getElementById("jobsPanel").open'), false);

  // Подгрузка ранних сообщений живой сессии по курсору
  assert.equal(await evaluate('document.getElementById("loadOlderButton").hidden'), false);
  await evaluate('document.getElementById("loadOlderButton").click()');
  await until('document.getElementById("feed").textContent.includes("Ранняя живая реплика")');
  await until('document.getElementById("loadOlderButton").hidden');
  const liveOrder = await evaluate('Array.from(document.querySelectorAll("#feed .message-text")).map(function (element) { return element.textContent; }).join("|")');
  assert.equal(liveOrder.indexOf('Ранняя живая реплика') < liveOrder.indexOf('И еще хотелось бы картинки'), true);

  // Permission allow/deny и XSS, как раньше
  assert.equal(await evaluate('document.querySelectorAll("#pendingArea img, #jobsPanel img").length'), 0);
  await evaluate('document.querySelector("#pendingArea button").click()');
  await until('document.querySelectorAll("#pendingArea button").length === 0');
  assert.deepEqual(permissionRequests[0], {pid: 32120, requestId: 'smoke-allow', behavior: 'allow'});
  feed.pending = [permissionFixture('smoke-deny')];
  await until('document.querySelectorAll("#pendingArea button").length === 2');
  await evaluate('document.querySelectorAll("#pendingArea button")[1].click()');
  await until('document.querySelectorAll("#pendingArea button").length === 0');
  assert.equal(permissionRequests[1].behavior, 'deny');
  await screenshot('bridge-permission-390.png');

  // Чипы изображений: имя файла из basename заглушки, размеры, без плейсхолдера и сырого [Image: source]
  assert.equal(await evaluate('document.querySelectorAll("#feed .image-chip").length'), 2);
  assert.equal(await evaluate('document.querySelector("#feed .image-chip .image-chip-label").textContent'), '45.png · 6×4');
  assert.equal(await evaluate('document.querySelectorAll("#feed .image-chip")[1].querySelector(".image-chip-label").textContent'), 'Изображение · PNG · 6×4');
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("Вложение: изображение")'), false);
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("[Image: source")'), false);
  assert.equal(await evaluate('document.querySelectorAll("#feed .image-chip")[1].classList.contains("own")'), true);

  // Клик по чипу: dialog открывается, реальный PNG декодируется браузером
  await evaluate('document.querySelector("#feed .image-chip").click()');
  await until('document.getElementById("imagePanel").open');
  await until('document.getElementById("imageView").naturalWidth === 6');
  assert.equal(await evaluate('document.getElementById("imageTitle").textContent'), '45.png · 6×4');
  assert.equal(await evaluate('document.getElementById("imageView").src.includes("/api/image?pid=32120&id=0123456789abcdef")'), true);
  assert.equal(await evaluate('document.getElementById("imageError").hidden'), true);

  // Polling не закрывает открытый просмотр и не пересоздает img
  await evaluate('document.getElementById("imageView").__smokeMarker = 5');
  await new Promise(resolve => setTimeout(resolve, 2700));
  assert.equal(await evaluate('document.getElementById("imagePanel").open'), true);
  assert.equal(await evaluate('document.getElementById("imageView").__smokeMarker'), 5);
  // Подгруженная ранняя реплика не дублируется поллингом
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Ранняя живая реплика").length - 1'), 1);

  // Закрытие кнопкой: история ленты сохраняется, src очищается
  await evaluate('document.getElementById("imageCloseButton").click()');
  await until('!document.getElementById("imagePanel").open');
  assert.equal(await evaluate('document.getElementById("imageView").getAttribute("src")'), null);
  assert.equal(await evaluate('document.querySelectorAll("#feed .image-chip").length'), 2);

  // Недоступное изображение: состояние ошибки вместо сломанной картинки
  await evaluate('document.querySelectorAll("#feed .image-chip")[1].click()');
  await until('document.getElementById("imagePanel").open');
  await until('!document.getElementById("imageError").hidden');
  assert.equal(await evaluate('document.getElementById("imageView").hidden'), true);
  await pressEscape();
  await until('!document.getElementById("imagePanel").open');

  // Карточка результата задачи: одна, свернута, заголовок текстом, без сырых тегов конверта
  assert.equal(await evaluate('document.querySelectorAll("#feed details.task-result").length'), 1);
  assert.equal(await evaluate('document.querySelector("#feed details.task-result").open'), false);
  assert.equal(await evaluate('document.querySelector("#feed details.task-result .detail-summary-title").textContent'), 'Задача завершена: Разбор транскрипта ' + unsafeText);
  assert.equal(await evaluate('document.querySelectorAll("#feed details.task-result img").length'), 0);
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("subagent_tokens")'), false);
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("task-notification")'), false);
  assert.equal(await evaluate('document.querySelector("#feed details.task-result").textContent.includes("Панель VS Code")'), false);

  // Раскрытие: отчет с markdown и отдельные метрики duration/tokens
  await evaluate('document.querySelector("#feed details.task-result summary").click()');
  assert.equal(await evaluate('document.querySelector("#feed details.task-result").open'), true);
  assert.equal(await evaluate('document.querySelector("#feed details.task-result .message-text strong").textContent'), 'Отчет');
  const taskCardMeta = await evaluate('document.querySelector("#feed details.task-result .task-result-meta").textContent');
  assert.equal(taskCardMeta.includes('3m 12s'), true);
  assert.equal(taskCardMeta.includes('30.6k tokens'), true);

  // Polling с измененной лентой пересобирает feed, но раскрытие карточки сохраняется
  feed.items.push({id: 'event-5', kind: 'message', role: 'assistant', text: 'Продолжение после карточки', at: 2000});
  await until('document.getElementById("feed").textContent.includes("Продолжение после карточки")');
  assert.equal(await evaluate('document.querySelectorAll("#feed details.task-result").length'), 1);
  assert.equal(await evaluate('document.querySelector("#feed details.task-result").open'), true);
  await screenshot('bridge-task-result-390.png');

  // Скрытый select остается контроллером, picker показывает текущий режим
  assert.equal(await evaluate('document.getElementById("permissionMode").value'), 'plan');
  assert.equal(await evaluate('document.getElementById("permissionMode").offsetParent'), null);
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Plan');

  // Разметка меню: role=menu, пять menuitemradio, auto/bypass недоступны, текущий отмечен
  assert.equal(await evaluate('document.getElementById("permissionModeMenu").getAttribute("role")'), 'menu');
  assert.equal(await evaluate('document.querySelectorAll("#permissionModeOptions button[data-mode][role=\'menuitemradio\']").length'), 5);
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'auto\']").disabled'), true);
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'bypassPermissions\']").disabled'), true);
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'plan\']").getAttribute("aria-checked")'), 'true');
  assert.equal(await evaluate("document.querySelector(\"#permissionModeOptions button[data-mode='plan'] .mode-check\").textContent"), '✓');

  // Реальное открытие меню, popup вверх
  await openPicker();
  await until('document.getElementById("permissionPicker").open && document.getElementById("permissionModeButton").getAttribute("aria-expanded") === "true"');
  assert.equal(await evaluate('(function(){const menu=document.getElementById("permissionModeMenu").getBoundingClientRect();const button=document.getElementById("permissionModeButton").getBoundingClientRect();return menu.bottom <= button.top + 8})()'), true);
  assert.equal(await evaluate('(function(){const menu=document.getElementById("permissionModeMenu").getBoundingClientRect();return menu.top >= 0 && menu.left >= 0 && menu.right <= 390})()'), true);
  await screenshot('bridge-menu-390.png');

  // Выбор manual реальным кликом: запрос ушел, меню закрылось, label обновился
  await clickModeButton('manual');
  await until('document.getElementById("permissionMode").value === "manual" && !document.getElementById("permissionMode").disabled');
  assert.deepEqual(modeRequests[0], {pid: 32120, mode: 'manual'});
  assert.equal(await evaluate('document.getElementById("permissionPicker").open'), false);
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Manual');

  // acceptEdits: отмена confirm — запроса нет, режим остался
  await evaluate('window.confirm = function () {return false}');
  await openPicker();
  await clickModeButton('acceptEdits');
  await new Promise(resolve => setTimeout(resolve, 300));
  assert.equal(modeRequests.length, 1);
  assert.equal(await evaluate('document.getElementById("permissionMode").value'), 'manual');
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Manual');

  // acceptEdits: подтверждение — запрос ушел
  await evaluate('window.confirm = function () {return true}');
  await openPicker();
  await clickModeButton('acceptEdits');
  await until('document.getElementById("permissionMode").value === "acceptEdits" && !document.getElementById("permissionMode").disabled');
  assert.equal(modeRequests.length, 2);
  assert.deepEqual(modeRequests[1], {pid: 32120, mode: 'acceptEdits'});

  // Ошибка сервера при смене режима — откат на предыдущий
  failModeRequests = true;
  await openPicker();
  await clickModeButton('manual');
  await until('!document.getElementById("permissionMode").disabled');
  assert.equal(modeRequests.length, 3);
  assert.deepEqual(modeRequests[2], {pid: 32120, mode: 'manual'});
  assert.equal(await evaluate('document.getElementById("permissionMode").value'), 'acceptEdits');
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Edit automatically');
  failModeRequests = false;

  // Polling обновляет текущий check, не пересоздавая открытое меню
  await openPicker();
  await evaluate('document.getElementById("permissionModeOptions").__smokeMarker = 7; document.querySelector("#permissionModeOptions button[data-mode=\'plan\']").__smokeMarker = 9');
  feed.permissionMode = 'plan';
  await until('document.querySelector("#permissionModeOptions button[data-mode=\'plan\']").getAttribute("aria-checked") === "true"');
  assert.equal(await evaluate('document.getElementById("permissionModeOptions").__smokeMarker'), 7);
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'plan\']").__smokeMarker'), 9);
  assert.equal(await evaluate('document.getElementById("permissionPicker").open'), true);
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Plan');

  // Текущий bypassPermissions отмечен, хотя кнопка недоступна
  feed.permissionMode = 'bypassPermissions';
  await until('document.getElementById("permissionMode").value === "bypassPermissions"');
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'bypassPermissions\']").getAttribute("aria-checked")'), 'true');
  assert.equal(await evaluate('document.querySelector("#permissionModeOptions button[data-mode=\'bypassPermissions\']").disabled'), true);
  assert.equal(await evaluate('document.getElementById("permissionModeLabel").textContent'), 'Bypass permissions');

  // Escape и клик вне меню закрывают picker
  await evaluate('document.dispatchEvent(new KeyboardEvent("keydown", {key: "Escape", bubbles: true}))');
  assert.equal(await evaluate('document.getElementById("permissionPicker").open'), false);
  await openPicker();
  await until('document.getElementById("permissionPicker").open');
  await evaluate('document.body.click()');
  assert.equal(await evaluate('document.getElementById("permissionPicker").open'), false);

  // Панель заданий: native dialog через showModal, сводка, карта, фоновые
  await evaluate('document.getElementById("jobsButton").click()');
  await until('document.getElementById("jobsPanel").open');
  assert.equal(await evaluate('document.getElementById("jobsTitle").textContent'), 'Agent map');
  assert.equal(await evaluate('document.getElementById("jobsSummary").textContent.startsWith("12 agents")'), true);
  assert.equal(await evaluate('document.getElementById("jobsRoot").textContent.includes("Тестовая сессия")'), true);
  assert.equal(await evaluate('document.querySelectorAll("#jobsList button[data-job-id]").length'), 12);
  assert.equal(await evaluate('document.querySelectorAll("#backgroundJobsList button[data-job-id]").length'), 2);
  assert.equal(await evaluate('document.getElementById("backgroundJobs").hidden'), false);
  assert.equal(await evaluate('document.querySelectorAll("#jobsList img, #backgroundJobsList img, #jobsRoot img").length'), 0);

  // Карточка агента: подробности с именем, статусом, usage, lastTool, note
  await evaluate('document.querySelector("#jobsList button[data-job-id=\'agent-running\']").click()');
  await until('!document.getElementById("jobDetails").hidden');
  const detailsText = await evaluate('document.getElementById("jobDetails").textContent');
  assert.equal(detailsText.includes('Проверка кода'), true);
  assert.equal(detailsText.includes('Работает'), true);
  assert.equal(detailsText.includes('Последний инструмент: Read'), true);
  assert.equal(detailsText.includes('1m 5s'), true);
  assert.equal(detailsText.includes('1.5k tokens'), true);
  assert.equal(detailsText.includes('Вызовов инструментов: 7'), true);
  assert.equal(detailsText.includes('тестовая заметка'), true);
  assert.equal(await evaluate('document.querySelector("#jobsList button[data-job-id=\'agent-running\']").getAttribute("aria-pressed")'), 'true');
  assert.equal(await evaluate('document.querySelectorAll("#jobDetails img").length'), 0);

  // Polling: dialog не закрывается, detail сохраняется по job id, скролл списка сохраняется
  const savedScroll = await evaluate('(function(){const content=document.getElementById("jobsContent");content.scrollTop=Math.min(120, content.scrollHeight-content.clientHeight);return content.scrollTop})()');
  assert.equal(savedScroll > 0, true);
  feed.jobs[0].lastTool = 'Grep';
  await until('document.getElementById("jobDetails").textContent.includes("Последний инструмент: Grep")');
  assert.equal(await evaluate('document.getElementById("jobsPanel").open'), true);
  assert.equal(await evaluate('document.getElementById("jobDetails").hidden'), false);
  assert.equal(await evaluate('document.getElementById("jobDetails").textContent.includes("Проверка кода")'), true);
  assert.equal(await evaluate('document.getElementById("jobsContent").scrollTop'), savedScroll);
  assert.equal(await evaluate('document.querySelector("#jobsList button[data-job-id=\'agent-running\']").getAttribute("aria-pressed")'), 'true');

  // Escape закрывает native dialog
  await pressEscape();
  await until('!document.getElementById("jobsPanel").open');

  // Клик по backdrop закрывает dialog
  await evaluate('document.getElementById("jobsButton").click()');
  await until('document.getElementById("jobsPanel").open');
  await evaluate('(function(){const panel=document.getElementById("jobsPanel");const bounds=panel.getBoundingClientRect();panel.dispatchEvent(new MouseEvent("click",{bubbles:true,clientX:bounds.left-20,clientY:bounds.top-20}))})()');
  await until('!document.getElementById("jobsPanel").open');

  // Кнопка доступна при 0 агентов
  feed.jobs = [];
  await until('document.getElementById("jobsButtonLabel").textContent === "0 agents"');
  await evaluate('document.getElementById("jobsButton").click()');
  await until('document.getElementById("jobsPanel").open');
  assert.equal(await evaluate('document.getElementById("jobsSummary").textContent.startsWith("0 agents")'), true);
  assert.equal(await evaluate('document.getElementById("agentMap").classList.contains("empty")'), true);
  await evaluate('document.getElementById("jobsCloseButton").click()');
  await until('!document.getElementById("jobsPanel").open');
  feed.jobs = agentJobs.concat(backgroundJobs);
  await until('document.getElementById("jobsButtonLabel").textContent.startsWith("12 agents")');

  // Мобильная верстка без горизонтального overflow на 390 и 320
  assert.equal(await evaluate('document.documentElement.scrollWidth <= 390'), true);
  await cdp('Emulation.setDeviceMetricsOverride', {width: 320, height: 700, deviceScaleFactor: 1, mobile: true});
  await until('document.documentElement.scrollWidth <= 320');
  // На 320 модель, режим и отправка остаются видимыми и кликабельными при подписи agents+tasks
  await until('document.getElementById("jobsButtonLabel").textContent.includes("tasks")');
  const toolbarProbe = await evaluate('(function(){const probe=function(id){const element=document.getElementById(id);if(!element||!element.offsetParent)return id+":hidden";const bounds=element.getBoundingClientRect();if(bounds.width===0||bounds.right>320||bounds.left<0)return id+":out";const hit=document.elementFromPoint(bounds.left+bounds.width/2,bounds.top+bounds.height/2);if(!hit||!element.contains(hit)&&!hit.contains(element))return id+":covered";return ""};return ["composerModel","permissionModeButton","sendButton","jobsButton"].map(probe).filter(Boolean).join(",")})()');
  assert.equal(toolbarProbe, '');
  // Меню на 320 остается в пределах viewport (верх меню прокручивается при нехватке места)
  await openPicker();
  await until('document.getElementById("permissionPicker").open');
  assert.equal(await evaluate('(function(){const menu=document.getElementById("permissionModeMenu").getBoundingClientRect();const button=document.getElementById("permissionModeButton").getBoundingClientRect();return menu.top >= 0 && menu.left >= 0 && menu.right <= 320 && menu.bottom <= button.top + 8})()'), true);
  await screenshot('bridge-menu-320.png');
  await evaluate('document.getElementById("permissionPicker").open = false');

  // Десктоп: корень карты слева, дети справа; скриншот карты
  await cdp('Emulation.setDeviceMetricsOverride', {width: 1280, height: 800, deviceScaleFactor: 1, mobile: false});
  await evaluate('document.getElementById("jobsButton").click()');
  await until('document.getElementById("jobsPanel").open && document.querySelectorAll("#jobsList button[data-job-id]").length === 12');
  assert.equal(await evaluate('(function(){const root=document.getElementById("jobsRoot").getBoundingClientRect();const child=document.querySelector("#jobsList button[data-job-id]").getBoundingClientRect();return root.left + root.width/2 < child.left + child.width/2})()'), true);
  await screenshot('bridge-jobs-map-desktop.png');
  await evaluate('document.getElementById("jobsCloseButton").click()');
  await until('!document.getElementById("jobsPanel").open');

  // Смена маршрута закрывает dialog и picker
  await evaluate('document.getElementById("jobsButton").click()');
  await until('document.getElementById("jobsPanel").open');
  await openPicker();
  await evaluate('window.location.hash=""');
  await until('!document.getElementById("jobsPanel").open && document.getElementById("sessionView").hidden && !document.getElementById("permissionPicker").open');

  // Единый список: живая и сохраненная сессии, у истории честный ярлык
  await until('document.querySelectorAll("#sessionList .session-card").length === 2');
  const historyCardText = await evaluate('document.querySelectorAll("#sessionList .session-card")[1].textContent');
  assert.equal(historyCardText.includes('Старый диалог'), true);
  assert.equal(historyCardText.includes('История'), true);

  // Архивный вид: только чтение, без композера и live-действий, но с «Подробно»
  await cdp('Emulation.setDeviceMetricsOverride', {width: 390, height: 844, deviceScaleFactor: 1, mobile: true});
  await evaluate('document.querySelectorAll("#sessionList .session-card")[1].click()');
  await until('document.getElementById("feed").textContent.includes("Архивное сообщение")');
  assert.equal(await evaluate('document.documentElement.scrollWidth <= 390'), true);
  assert.equal(await evaluate('window.location.hash.includes("key=" + "' + archiveKeyFixture + '")'), true);
  assert.equal(await evaluate('document.getElementById("composer").hidden'), true);
  assert.equal(await evaluate('document.getElementById("sessionMenu").hidden'), false);
  assert.equal(await evaluate('document.getElementById("renameButton").hidden'), true);
  assert.equal(await evaluate('document.getElementById("modelButton").hidden'), true);
  assert.equal(await evaluate('document.getElementById("pageTitle").textContent'), 'Старый диалог');
  assert.equal((await evaluate('document.getElementById("pageSubtitle").textContent')).includes('только чтение'), true);
  assert.equal(await evaluate('document.querySelectorAll("#pendingArea button").length'), 0);
  assert.equal(await evaluate('document.querySelectorAll("#feed details.task-result").length'), 1);
  assert.equal(await evaluate('document.querySelectorAll("#feed .image-chip").length'), 1);

  // Служебные блоки архива скрыты по умолчанию и раскрываются переключателем «Подробно»
  assert.equal(await evaluate('document.querySelectorAll("#feed details.tool").length'), 0);
  await evaluate('document.getElementById("detailToggle").click()');
  assert.equal(await evaluate('document.querySelectorAll("#feed details.tool").length'), 1);
  assert.equal(await evaluate('document.querySelector("#feed details.tool .detail-summary-title").textContent'), 'Bash ls');
  await evaluate('document.getElementById("detailToggle").click()');
  assert.equal(await evaluate('document.querySelectorAll("#feed details.tool").length'), 0);

  // Изображение архива открывается по ключу каталога
  await evaluate('document.querySelector("#feed .image-chip").click()');
  await until('document.getElementById("imagePanel").open');
  await until('document.getElementById("imageView").naturalWidth === 6');
  assert.equal(await evaluate('document.getElementById("imageView").src.includes("/api/image?key=" + "' + archiveKeyFixture + '" + "&id=aaaa1111bbbb2222")'), true);
  await evaluate('document.getElementById("imageCloseButton").click()');
  await until('!document.getElementById("imagePanel").open');

  // Два шага подгрузки: более ранняя страница встает перед уже загруженной, порядок DOM точный
  assert.equal(await evaluate('document.getElementById("loadOlderButton").hidden'), false);
  await evaluate('document.getElementById("loadOlderButton").click()');
  await until('document.getElementById("feed").textContent.includes("Среднее архивное сообщение")');
  assert.equal(await evaluate('document.getElementById("loadOlderButton").hidden'), false);
  let archiveOrder = await evaluate('Array.from(document.querySelectorAll("#feed .message-text")).map(function (element) { return element.textContent; }).join("|")');
  assert.equal(archiveOrder.indexOf('Среднее архивное сообщение') < archiveOrder.indexOf('Архивное сообщение'), true);
  await evaluate('document.getElementById("loadOlderButton").click()');
  await until('document.getElementById("feed").textContent.includes("Самое раннее сообщение")');
  await until('document.getElementById("loadOlderButton").hidden');
  archiveOrder = await evaluate('Array.from(document.querySelectorAll("#feed .message-text")).map(function (element) { return element.textContent; }).join("|")');
  assert.equal(archiveOrder.indexOf('Самое раннее сообщение') < archiveOrder.indexOf('Среднее архивное сообщение'), true);
  assert.equal(archiveOrder.indexOf('Среднее архивное сообщение') < archiveOrder.indexOf('Архивное сообщение'), true);

  // Polling архива не дублирует подгруженные страницы
  await new Promise(resolve => setTimeout(resolve, 2700));
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Самое раннее сообщение").length - 1'), 1);
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Среднее архивное сообщение").length - 1'), 1);
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Архивное сообщение").length - 1'), 1);
  assert.equal(await evaluate('document.getElementById("composer").hidden'), true);
  await screenshot('bridge-archive-390.png');

  // Запоздалый ответ догрузки A после перехода на живую сессию и запуска B:
  // чужая история не вставляется, кнопка не реанимируется, дублей нет.
  await evaluate('window.location.hash = "#pid=32120"');
  await until('document.getElementById("feed").textContent.includes("И еще хотелось бы картинки")');
  await evaluate('window.location.hash = "#key=' + archiveKeyFixture + '"');
  await until('document.getElementById("feed").textContent.includes("Архивное сообщение")');
  holdOlderRequests = true;
  await evaluate('document.getElementById("loadOlderButton").click()');
  await until('document.getElementById("loadOlderButton").disabled');
  await evaluate('window.location.hash = "#pid=32120"');
  await until('document.getElementById("feed").textContent.includes("И еще хотелось бы картинки")');
  await evaluate('document.getElementById("loadOlderButton").click()');
  await until('document.getElementById("feed").textContent.includes("Ранняя живая реплика")');
  await until('document.getElementById("loadOlderButton").hidden');
  holdOlderRequests = false;
  heldOlderResponses.splice(0).forEach(held => held.end(JSON.stringify(archiveOlderPage)));
  await new Promise(resolve => setTimeout(resolve, 400));
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("Среднее архивное сообщение")'), false);
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Ранняя живая реплика").length - 1'), 1);
  assert.equal(await evaluate('document.getElementById("loadOlderButton").hidden'), true);
  await new Promise(resolve => setTimeout(resolve, 2700));
  assert.equal(await evaluate('document.getElementById("feed").textContent.split("Ранняя живая реплика").length - 1'), 1);
  assert.equal(await evaluate('document.getElementById("feed").textContent.includes("Среднее архивное сообщение")'), false);

  assert.equal(await evaluate('!!window.fixtureInjection'), false);
  assert.equal(unexpectedRequest, '');
  console.log('PASS: JS syntax; permission allow/deny; XSS escaped; image chips with dimensions, no placeholder/raw source, click opens viewer with real PNG decode, polling keeps viewer, close preserves feed and clears src, missing image error state, Escape closes; task result card collapsed, escaped title, markdown report and usage meta on expand, no raw envelope tags, polling keeps it open; mode menu real clicks (manual, acceptEdits confirm cancel/allow, error rollback); auto/bypass disabled with current bypass checked; picker close on select/outside/Escape; polling keeps open menu and updates check; jobs dialog showModal, map, details with usage/lastTool/note, polling keeps dialog/detail/scroll; backdrop/Escape/close button; 0 agents; 390/320 no overflow; desktop root left children right; route cleanup; live load-older prepends without duplicates; unified list with history badge; archive view read-only (no composer/pending/rename/model, detailed toggle works), image by catalog key, task card renders, two-step older paging with exact DOM order and exhausted cursor, polling without duplicates; delayed older response after route change and a newer request does not mutate or re-enable. No live session contacted.');
} finally {
  if (socket) socket.close();
  if (browser) browser.kill();
  server.closeAllConnections();
  await new Promise(resolve => server.close(resolve));
}
