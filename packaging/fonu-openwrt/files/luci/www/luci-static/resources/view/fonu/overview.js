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
	if (!addr || !hostname) return null;
	if (addr.host === '127.0.0.1' || addr.host === '[::1]') return null;
	var host = hostname;
	if (host.indexOf(':') >= 0 && host.charAt(0) !== '[') host = '[' + host + ']';
	return 'http://' + host + ':' + addr.port + '/';
}
function row(label, content) {
	return E('div', { 'class': 'cbi-value' }, [
		E('label', { 'class': 'cbi-value-title' }, label),
		E('div', { 'class': 'cbi-value-field' }, content)
	]);
}

return view.extend({
	load: function() { return statusCall().catch(function() { return null; }); },
	render: function(initial) {
		var busy = false, controls = [], last = null;
		var statusText = E('span', {}, '正在获取状态…');
		var address = E('span', {}, '—');
		var open = E('a', { 'class': 'btn cbi-button cbi-button-action', 'target': '_blank', 'rel': 'noopener noreferrer', 'aria-disabled': 'true' }, '打开管理后台');
		var bootText = E('span', {}, '—');
		var dataText = E('span', {}, '—');
		var bootButton = E('button', { 'class': 'btn cbi-button cbi-button-neutral', 'type': 'button', 'disabled': true }, '切换开机自启');
		function update(s) {
			last = s && typeof s.running === 'boolean' ? s : null;
			statusText.textContent = !last ? '状态未知' : last.running ? '运行中' : '未运行';
			statusText.style.color = last && last.running ? 'var(--success-color, #269144)' : '';
			var url = last && panelUrl(last.listen, window.location.hostname);
			address.textContent = url || (last ? '当前监听地址无法从此处打开' : '—');
			if (url && last.running) {
				open.href = url;
				open.removeAttribute('aria-disabled');
				open.style.pointerEvents = '';
			} else {
				open.removeAttribute('href');
				open.setAttribute('aria-disabled', 'true');
				open.style.pointerEvents = 'none';
			}
			bootText.textContent = !last ? '未知' : last.autostart ? (last.enabled ? '已启用' : '已设置，但服务配置未启用') : '已禁用';
			bootButton.textContent = last && last.autostart ? '关闭开机自启' : '开启开机自启';
			bootButton.disabled = busy || !last || !L.hasViewPermission();
			dataText.textContent = last ? last.data_dir : '—';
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
				if (method === 'start' || method === 'restart') window.location.reload();
			}).catch(function(err) {
				ui.addNotification(null, E('p', {}, String(err.message || err)), 'error');
			}).finally(function() { busy = false; return refresh(); });
		}
		['start', 'stop', 'restart'].forEach(function(method, i) {
			controls.push(E('button', { 'class': 'btn cbi-button cbi-button-action', 'type': 'button', 'click': function() { return invoke(method); }, 'style': 'margin-right:.5em' }, ['启动', '停止', '重启'][i]));
		});
		bootButton.addEventListener('click', function() { if (last) invoke(last.autostart ? 'disable' : 'enable'); });

		var m = new form.Map('fonu', '服务配置', '修改监听地址后保存并应用；不要将管理端口暴露到公网。');
		var s = m.section(form.NamedSection, 'main', 'fonu');
		s.addremove = false;
		var enabled = s.option(form.Flag, 'enabled', '启用服务', '关闭后保存并应用将停止服务；首次安装默认开启。');
		enabled.rmempty = false;
		var listen = s.option(form.Value, 'listen', '管理后台监听地址', '使用 :6893 监听所有地址，或指定 LAN IP，例如 192.168.8.2:6893。IPv6 使用 [地址]:端口。');
		listen.rmempty = false;
		listen.placeholder = ':6893';
		listen.validate = function(section_id, value) { return validListen(value) ? true : '请输入有效的 IP:端口，例如 :6893 或 192.168.8.2:6893。'; };

		var info = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, '服务'),
			E('div', { 'class': 'cbi-section-node' }, [
				row('服务状态', statusText),
				row('管理后台地址', address),
				row('管理后台', open),
				row('相关链接', [
					E('a', { 'class': 'btn cbi-button cbi-button-action', 'href': 'https://github.com/O96u/Fonu', 'target': '_blank', 'rel': 'noopener noreferrer', 'style': 'margin-right:.5em' }, 'GitHub'),
					E('a', { 'class': 'btn cbi-button cbi-button-neutral', 'href': 'https://muxui.com/projects/fonu', 'target': '_blank', 'rel': 'noopener noreferrer' }, '使用文档')
				]),
				row('服务控制', controls),
				row('开机自启', [bootText, ' ', bootButton]),
				row('数据目录', [dataText, E('div', { 'class': 'cbi-value-description' }, '为防止误切换数据库，数据目录仅显示。迁移前请停止服务并完整备份。')]),
				E('div', { 'class': 'cbi-value-description' }, 'Fonu 不会自动放行 WAN 防火墙。首次使用请在可信内网完成管理员初始化。')
			])
		]);
		update(initial);
		poll.add(function() { return busy ? Promise.resolve() : refresh(); }, 5);
		return m.render().then(function(node) {
			return E('div', { 'class': 'cbi-map' }, [E('h2', {}, 'Fonu 反代'), E('div', { 'class': 'cbi-map-descr' }, '管理 OpenWrt 上的 Fonu 服务，并打开完整的 Fonu 管理后台。'), info, node]);
		});
	}
});
