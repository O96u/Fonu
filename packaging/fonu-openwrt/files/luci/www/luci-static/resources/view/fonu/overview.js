'use strict';
'require view';
'require form';
'require rpc';
'require poll';
'require ui';
'require validation';

var statusCall = rpc.declare({ object: 'luci.fonu', method: 'status', expect: { '': {} }, reject: true });
var actions = {};
['start', 'stop', 'restart', 'enable', 'disable'].forEach(function(method) {
	actions[method] = rpc.declare({ object: 'luci.fonu', method: method, expect: { '': {} }, reject: true });
});

function parseListen(value) {
	var match = /^(\[[^\]]+\]|[^:\s]*):(\d+)$/.exec(value || '');
	if (!match || +match[2] < 1 || +match[2] > 65535) return null;
	return { host: match[1], port: +match[2] };
}
function validListen(value) {
	var addr = parseListen(value);
	if (!addr) return false;
	if (!addr.host) return true;
	if (addr.host.charAt(0) === '[') return !!validation.parseIPv6(addr.host.slice(1, -1));
	return !!validation.parseIPv4(addr.host);
}
function panelUrl(value, hostname) {
	var addr = parseListen(value);
	if (!addr || !hostname || !validListen(value)) return null;
	if (/^127\./.test(addr.host) || addr.host === '[::1]') return null;
	var host = addr.host && addr.host !== '0.0.0.0' && addr.host !== '[::]' ? addr.host : hostname;
	if (host.indexOf(':') >= 0 && host.charAt(0) !== '[') host = '[' + host + ']';
	return 'http://' + host + ':' + addr.port + '/';
}
function splitListen(value) {
	var addr = parseListen(value);
	if (!addr) return { host: '', port: '' };
	return { host: addr.host.replace(/^\[|\]$/g, '') || '0.0.0.0', port: String(addr.port) };
}
function joinListen(host, port) {
	if (host === '0.0.0.0') return ':' + port;
	return (host.indexOf(':') >= 0 ? '[' + host + ']' : host) + ':' + port;
}
function validHost(host) {
	return !!(validation.parseIPv4(host) || validation.parseIPv6(host));
}
function validDataDir(value) {
	// Only dedicated persistent directories, not OS roots or volatile RAM.
	if (typeof value !== 'string' || !/^\/[^/\s]+(?:\/[^/]+)+$/.test(value) ||
	    /[\x00-\x1f\x7f]/.test(value) || /(?:^|\/)\.{1,2}(?:\/|$)/.test(value))
		return false;
	return value === '/etc/fonu' || /^\/(?:mnt|media|srv|opt|overlay)\/[^/]+(?:\/[^/]+)*$/.test(value);
}
function staticOption(section, key, label, content) {
	var o = section.option(form.DummyValue, key, label);
	o.renderWidget = function() { return content; };
	o.parse = function() { return Promise.resolve(); };
	return o;
}

return view.extend({
	load: function() { return statusCall().catch(function() { return null; }); },
	render: function(initial) {
		var busy = false, controls = [], last = null;
		var statusText = E('span', {}, '正在获取状态…');
		var address = E('a', { 'target': '_blank', 'rel': 'noopener noreferrer' }, '—');
		var open = E('a', { 'class': 'btn cbi-button cbi-button-action', 'target': '_blank', 'rel': 'noopener noreferrer', 'aria-disabled': 'true' }, '打开管理后台');
		var bootCheck = E('input', { 'type': 'checkbox', 'disabled': true, 'aria-label': '开机自启' });
		var bootHint = E('span', { 'class': 'cbi-value-description' }, '');
		function update(s) {
			last = s && typeof s.running === 'boolean' ? s : null;
			statusText.textContent = !last ? '状态未知' : last.running ? '运行中' : '未运行';
			statusText.style.color = last && last.running ? 'var(--success-color, #269144)' : '';
			var url = last && panelUrl(last.listen, window.location.hostname);
			address.textContent = url || (last ? '当前监听地址无法从此处打开' : '—');
			if (url && last.running) address.href = url;
			else address.removeAttribute('href');
			if (url && last.running) {
				open.href = url;
				open.removeAttribute('aria-disabled');
				open.style.pointerEvents = '';
			} else {
				open.removeAttribute('href');
				open.setAttribute('aria-disabled', 'true');
				open.style.pointerEvents = 'none';
			}
			bootCheck.checked = !!(last && last.autostart);
			bootCheck.disabled = busy || !last || !L.hasViewPermission();
			bootHint.textContent = !last ? '状态未知' : last.autostart && !last.enabled ? '已设置自启，但服务未启用。' : '切换后立即生效。';
			controls.forEach(function(b) { b.disabled = busy || !last || !L.hasViewPermission(); });
		}
		function refresh() { return statusCall().then(update).catch(function() { update(null); }); }
		function invoke(method) {
			if (busy || !last || !L.hasViewPermission()) return;
			busy = true;
			update(last);
			return actions[method]().then(function(reply) {
				if (!reply.success) throw new Error('服务操作失败，请检查系统日志。');
				// Start/restart may update enabled=1. Reload the form rather
				// than leaving an obsolete checkbox that could be saved later.
				if ((method === 'start' || method === 'restart') && !last.enabled) window.location.reload();
			}).catch(function(err) {
				ui.addNotification(null, E('p', {}, String(err.message || err)), 'error');
			}).finally(function() { busy = false; return refresh(); });
		}
		['start', 'stop', 'restart'].forEach(function(method, i) {
			controls.push(E('button', { 'class': 'btn cbi-button cbi-button-action', 'type': 'button', 'click': function() { return invoke(method); }, 'style': 'margin-right:.5em' }, ['启动', '停止', '重启'][i]));
		});
		bootCheck.addEventListener('change', function() {
			if (last) invoke(bootCheck.checked ? 'enable' : 'disable');
		});

		var m = new form.Map('fonu', 'Fonu 反代', '配置 OpenWrt 上的 Fonu 服务，并打开管理后台。');
		var s = m.section(form.NamedSection, 'main', 'fonu', '服务');
		s.addremove = false;
		staticOption(s, '_status', '服务状态', statusText);
		staticOption(s, '_address', '管理后台地址', address);
		staticOption(s, '_open', '管理后台', open);
		staticOption(s, '_links', '相关链接', E('div', {}, [
			E('a', { 'class': 'btn cbi-button cbi-button-action', 'href': 'https://github.com/O96u/Fonu', 'target': '_blank', 'rel': 'noopener noreferrer', 'style': 'margin-right:.5em' }, 'GitHub'),
			E('a', { 'class': 'btn cbi-button cbi-button-neutral', 'href': 'https://muxui.com/projects/fonu', 'target': '_blank', 'rel': 'noopener noreferrer' }, '使用文档')
		]));
		staticOption(s, '_controls', '服务控制', E('div', {}, controls));
		var enabled = s.option(form.Flag, 'enabled', '启用服务');
		enabled.rmempty = false;
		staticOption(s, '_boot', '开机自启', E('div', {}, [bootCheck, ' ', bootHint]));

		// Both virtual fields map to the original UCI listen option. Either
		// change writes the complete pair, preserving beta.3 compatibility.
		var port = s.option(form.Value, '_listen_port', '管理后台端口', 'Fonu Web 管理后台使用的端口。');
		var host = s.option(form.Value, '_listen_host', '管理监听地址', '0.0.0.0 表示监听所有 IPv4 地址；开启下方 IPv6 选项后也支持 IPv6。请勿向公网开放。');
		var adminIPv6 = s.option(form.Flag, 'admin_ipv6', '管理后台 IPv6 监听', '默认关闭。开启后管理后台可能直接暴露到公网 IPv6，仅在确有需要并已配置防火墙访问限制时开启。与反代入口 IPv6 无关。');
		adminIPv6.default = '0';
		adminIPv6.rmempty = false;
		port.rmempty = host.rmempty = false;
		port.cfgvalue = function(id) { return splitListen(m.data.get('fonu', id, 'listen') || ':6893').port; };
		host.cfgvalue = function(id) { return splitListen(m.data.get('fonu', id, 'listen') || ':6893').host; };
		port.validate = function(id, value) { return /^\d+$/.test(value) && +value >= 1 && +value <= 65535 ? true : '请输入 1–65535 的端口。'; };
		host.validate = function(id, value) {
			if (!validHost(value)) return '请输入有效的 IPv4 或 IPv6 地址。';
			if (value.indexOf(':') >= 0 && adminIPv6.formvalue(id) !== '1') return '使用 IPv6 监听地址前请开启管理后台 IPv6 监听。';
			return true;
		};
		port.write = host.write = function(id) {
			var value = joinListen(host.formvalue(id), port.formvalue(id));
			if (!validListen(value)) throw new Error('无效的监听地址或端口。');
			return m.data.set('fonu', id, 'listen', value);
		};
		port.remove = host.remove = function() {};

		var data = s.option(form.Value, 'data_dir', '数据目录', '存储数据库、证书及持久化配置。修改前先停止服务、完整备份并迁移数据，确保磁盘已挂载；不会自动搬迁或删除旧数据。');
		data.rmempty = false;
		data.placeholder = '/etc/fonu';
		data.validate = function(id, value) {
			var current = m.data.get('fonu', id, 'data_dir') || '/etc/fonu';
			if (value === current) return true;
			if (!validDataDir(value)) return '请输入专用持久化目录，例如 /mnt/storage/fonu。';
			if (!last || last.running) return '请先停止 Fonu 服务，备份并迁移原数据后再修改目录。';
			return true;
		};

		update(initial);
		poll.add(function() { return busy ? Promise.resolve() : refresh(); }, 5);
		return m.render();
	}
});
