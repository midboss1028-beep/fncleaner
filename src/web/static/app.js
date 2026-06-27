const API = '/api';

const state = {
  currentPage: 'overview',
  scanId: null,
  scanResult: null,
  selectedItems: new Set(),
  activeFilter: 'all',
  pollTimer: null,
};

function showPage(name) {
  document.querySelectorAll('.page').forEach(page => page.classList.remove('active'));
  document.getElementById(`page-${name}`)?.classList.add('active');
  state.currentPage = name;
}

async function apiGet(path) {
  const res = await fetch(API + path);
  if (!res.ok) throw new Error(await readError(res));
  return res.json();
}

async function apiPost(path, body = {}) {
  const res = await fetch(API + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(await readError(res));
  return res.json();
}

async function readError(res) {
  try {
    const data = await res.json();
    return data.error || res.statusText;
  } catch {
    return res.text();
  }
}

function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / Math.pow(1024, i)).toFixed(1)} ${units[i]}`;
}

function riskLabel(risk) {
  if (risk === 'safe') return '安全';
  if (risk === 'caution') return '谨慎';
  return '危险';
}

function categoryLabel(name) {
  const map = {
    apt_cache: 'APT 缓存',
    temp_files: '临时文件',
    system_logs: '系统日志',
    trash: '回收站',
    thumbnails: '缩略图',
    pip_npm_cache: '开发缓存',
    empty_dirs: '空目录',
  };
  return map[name] || name;
}

function categoryMark(name) {
  const map = {
    apt_cache: 'APT',
    temp_files: 'TMP',
    system_logs: 'LOG',
    trash: 'BIN',
    thumbnails: 'IMG',
    pip_npm_cache: 'DEV',
    empty_dirs: 'DIR',
  };
  return map[name] || 'SYS';
}

function escHtml(value) {
  const div = document.createElement('div');
  div.textContent = value ?? '';
  return div.innerHTML;
}

async function loadOverview() {
  try {
    const data = await apiGet('/overview');
    renderDisks(data.disks || []);
    renderCategories(data.categories || []);
  } catch (err) {
    document.getElementById('disk-list').innerHTML = `<div class="empty-state">加载失败：${escHtml(err.message)}</div>`;
    document.getElementById('category-list').innerHTML = '';
  }
}

function renderDisks(disks) {
  const list = document.getElementById('disk-list');
  document.getElementById('disk-count').textContent = `${disks.length} 个挂载点`;
  document.getElementById('metric-cats').textContent = `${document.querySelectorAll('.cat-item').length || '--'} 类`;

  if (disks.length === 0) {
    list.innerHTML = '<div class="empty-state">没有读取到磁盘信息</div>';
    return;
  }

  const rootDisk = disks.find(d => d.path === '/') || disks[0];
  document.getElementById('hero-title').textContent = `系统盘剩余 ${rootDisk.free_human}`;
  document.getElementById('hero-copy').textContent = `${rootDisk.path} 已使用 ${rootDisk.used_percent.toFixed(1)}%，建议保留足够空间用于更新和日志。`;
  document.getElementById('hero-percent').textContent = `${rootDisk.used_percent.toFixed(0)}%`;
  document.querySelector('.meter-ring')?.style.setProperty('--meter', `${Math.min(rootDisk.used_percent, 100).toFixed(1)}%`);
  document.getElementById('metric-used').textContent = rootDisk.used_human;
  document.getElementById('metric-free').textContent = rootDisk.free_human;

  list.innerHTML = disks.map(d => {
    const level = d.used_percent >= 85 ? 'high' : d.used_percent >= 70 ? 'medium' : 'low';
    return `
      <article class="disk-item">
        <div>
          <div class="disk-path">${escHtml(d.path)}</div>
          <div class="disk-meta">${escHtml(d.used_human)} / ${escHtml(d.total_human)}，剩余 ${escHtml(d.free_human)}</div>
          <div class="disk-bar"><div class="disk-bar-fill ${level}" style="width:${Math.min(d.used_percent, 100).toFixed(1)}%"></div></div>
        </div>
        <strong>${d.used_percent.toFixed(1)}%</strong>
      </article>`;
  }).join('');
}

function renderCategories(categories) {
  const list = document.getElementById('category-list');
  document.getElementById('metric-cats').textContent = `${categories.length} 类`;
  if (categories.length === 0) {
    list.innerHTML = '<div class="empty-state">暂无清理分类</div>';
    return;
  }
  list.innerHTML = categories.map(cat => `
    <article class="cat-item">
      <div class="cat-mark">${categoryMark(cat.name)}</div>
      <div>
        <div class="cat-name">${categoryLabel(cat.name)}</div>
        <span class="pill ${cat.risk}">${riskLabel(cat.risk)}</span>
      </div>
    </article>
  `).join('');
}

async function startScan() {
  try {
    state.selectedItems.clear();
    state.scanResult = null;
    state.activeFilter = 'all';
    showPage('scanning');
    setScanProgress(0, '正在初始化扫描', '');
    const data = await apiPost('/scan');
    state.scanId = data.scan_id;
    pollScan();
  } catch (err) {
    alert(`启动扫描失败：${err.message}`);
    showPage('overview');
  }
}

function setScanProgress(progress, text, stats) {
  document.getElementById('scan-progress-fill').style.width = `${progress}%`;
  document.getElementById('scan-progress-text').textContent = text;
  document.getElementById('scan-stats').textContent = stats;
}

function pollScan() {
  if (state.pollTimer) clearInterval(state.pollTimer);
  state.pollTimer = setInterval(async () => {
    try {
      const status = await apiGet(`/scan/${state.scanId}`);
      setScanProgress(
        status.progress || 0,
        `正在扫描 ${status.progress || 0}%`,
        `已发现 ${status.item_count || 0} 项，共 ${formatBytes(status.total_size || 0)}`
      );

      if (status.status === 'completed') {
        clearInterval(state.pollTimer);
        state.pollTimer = null;
        await loadResults();
      }
      if (status.status === 'error') {
        clearInterval(state.pollTimer);
        state.pollTimer = null;
        alert('扫描出错，请重试');
        showPage('overview');
      }
    } catch (err) {
      console.error(err);
    }
  }, 700);
}

async function loadResults() {
  try {
    state.scanResult = await apiGet(`/scan/${state.scanId}/results`);
    state.selectedItems.clear();
    setFilter('all');
    showPage('results');
  } catch (err) {
    alert(`加载扫描结果失败：${err.message}`);
    showPage('overview');
  }
}

function setFilter(filter) {
  state.activeFilter = filter;
  document.querySelectorAll('.filter-btn').forEach(btn => {
    btn.classList.toggle('active', btn.dataset.risk === filter);
  });
  renderResults();
}

function getFilteredItems() {
  const items = state.scanResult?.items || [];
  if (state.activeFilter === 'all') return items;
  return items.filter(item => item.risk === state.activeFilter);
}

function renderResults() {
  const filtered = getFilteredItems();
  const totalSize = filtered.reduce((sum, item) => sum + (item.size || 0), 0);
  document.getElementById('total-items').textContent = filtered.length;
  document.getElementById('total-size').textContent = formatBytes(totalSize);

  const list = document.getElementById('results-list');
  if (filtered.length === 0) {
    list.innerHTML = '<div class="empty-state">这个分类下没有可清理项目</div>';
    updateCleanButton();
    return;
  }

  list.innerHTML = filtered.map(item => `
    <label class="result-item ${state.selectedItems.has(item.id) ? 'selected' : ''}">
      <input type="checkbox" class="result-checkbox" data-id="${escHtml(item.id)}" ${state.selectedItems.has(item.id) ? 'checked' : ''}>
      <div>
        <div class="result-name">${escHtml(item.name || item.path)}</div>
        <div class="result-path">${escHtml(item.path)}</div>
      </div>
      <div class="result-size">${escHtml(item.size_human || formatBytes(item.size))}</div>
    </label>
  `).join('');

  list.querySelectorAll('.result-checkbox').forEach(input => {
    input.addEventListener('change', () => {
      const id = input.dataset.id;
      if (input.checked) state.selectedItems.add(id);
      else state.selectedItems.delete(id);
      input.closest('.result-item')?.classList.toggle('selected', input.checked);
      updateCleanButton();
    });
  });

  updateCleanButton();
}

function updateCleanButton() {
  const count = state.selectedItems.size;
  const items = state.scanResult?.items || [];
  const selectedSize = items
    .filter(item => state.selectedItems.has(item.id))
    .reduce((sum, item) => sum + (item.size || 0), 0);
  document.getElementById('selected-count').textContent = count;
  document.getElementById('selected-size').textContent = formatBytes(selectedSize);
  document.getElementById('btn-clean-selected').disabled = count === 0;
}

function selectSafeItems() {
  const items = state.scanResult?.items || [];
  items.forEach(item => {
    if (item.risk === 'safe') state.selectedItems.add(item.id);
  });
  renderResults();
}

async function cleanSelected() {
  if (!state.scanId || state.selectedItems.size === 0) return;

  const items = state.scanResult?.items || [];
  const selected = items.filter(item => state.selectedItems.has(item.id));
  const size = selected.reduce((sum, item) => sum + (item.size || 0), 0);
  const cautionCount = selected.filter(item => item.risk !== 'safe').length;
  const message = [
    `即将清理 ${selected.length} 项，预计释放 ${formatBytes(size)}。`,
    cautionCount > 0 ? `其中 ${cautionCount} 项为谨慎级别，请确认不需要保留。` : '',
    '清理前会写入清单记录，但文件删除后不可直接恢复。',
    '确定继续吗？',
  ].filter(Boolean).join('\n\n');

  if (!confirm(message)) return;

  try {
    showPage('cleaning');
    const data = await apiPost('/clean', {
      scan_id: state.scanId,
      item_ids: [...state.selectedItems],
    });
    pollClean(data.clean_id);
  } catch (err) {
    alert(`启动清理失败：${err.message}`);
    showPage('results');
  }
}

function pollClean(cleanId) {
  const timer = setInterval(async () => {
    try {
      const result = await apiGet(`/clean/${cleanId}`);
      if (result.status === 'completed' || result.status === 'error') {
        clearInterval(timer);
        showCleanDone(result);
      }
    } catch (err) {
      clearInterval(timer);
      alert(`读取清理状态失败：${err.message}`);
      showPage('results');
    }
  }, 600);
}

function showCleanDone(result) {
  const summary = document.getElementById('clean-summary');
  const mark = document.getElementById('clean-result-mark');
  const title = document.getElementById('clean-result-title');
  const allFailed = result.failed_items > 0 && result.cleaned_items === 0;
  const partialFailed = result.failed_items > 0 && result.cleaned_items > 0;

  mark.classList.toggle('error', allFailed);
  mark.classList.toggle('warn', partialFailed);
  mark.textContent = allFailed ? '!' : partialFailed ? 'MID' : 'OK';
  title.textContent = allFailed ? '清理失败' : partialFailed ? '部分清理完成' : '清理完成';

  let html = `
    <p>成功清理 <strong>${result.cleaned_items}</strong> / ${result.total_items} 项</p>
    <div class="clean-freed">${formatBytes(result.freed_space)}</div>
    <p>清理清单：${escHtml(result.backup_path || '未生成')}</p>
  `;

  if (result.failed_items > 0) {
    html += '<div class="results-list">';
    (result.failures || []).forEach(failure => {
      html += `<div class="failure-item">${escHtml(failure.path)}<br>${escHtml(failure.error)}</div>`;
    });
    html += '</div>';
  }

  summary.innerHTML = html;
  showPage('clean-done');
}

async function loadHistory() {
  try {
    const data = await apiGet('/history');
    const list = document.getElementById('history-list');
    if (!data || data.length === 0) {
      list.innerHTML = '<div class="empty-state">暂无清理历史</div>';
      return;
    }
    list.innerHTML = data.reverse().map(item => `
      <article class="history-item">
        <div class="history-date">${new Date(item.created_at).toLocaleString('zh-CN')}</div>
        <div class="history-meta">${item.items?.length || 0} 项 · ${formatBytes(item.total_size || 0)} · ${escHtml(item.clean_id)}</div>
      </article>
    `).join('');
  } catch (err) {
    document.getElementById('history-list').innerHTML = `<div class="empty-state">加载失败：${escHtml(err.message)}</div>`;
  }
}

document.getElementById('btn-start-scan').addEventListener('click', startScan);
document.getElementById('btn-select-safe').addEventListener('click', selectSafeItems);
document.getElementById('btn-clean-selected').addEventListener('click', cleanSelected);
document.getElementById('btn-rescan').addEventListener('click', startScan);
document.getElementById('btn-back-home').addEventListener('click', () => {
  showPage('overview');
  loadOverview();
});
document.getElementById('btn-open-history').addEventListener('click', () => {
  showPage('history');
  loadHistory();
});
document.getElementById('btn-history-back').addEventListener('click', () => {
  showPage('overview');
  loadOverview();
});
document.querySelectorAll('.filter-btn').forEach(btn => {
  btn.addEventListener('click', () => setFilter(btn.dataset.risk));
});

loadOverview();
