const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const net = require('node:net');
const vm = require('node:vm');
const root = path.join(__dirname, '../files');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const js = read('luci/www/luci-static/resources/view/fonu/overview.js');
const context = {
  rpc: { declare: () => () => Promise.resolve({}) },
  view: { extend: x => x },
  validation: { parseIPv4: x => net.isIPv4(x), parseIPv6: x => net.isIPv6(x) }
};
vm.createContext(context);
vm.runInContext('(function(){' + js.replace('return view.extend({', 'globalThis.api = {parseListen, validListen, panelUrl, splitListen, joinListen, validDataDir}; return view.extend({') + '})()', context);
const { validListen, panelUrl, splitListen, joinListen, validDataDir } = context.api;
test('listener validation and safe URL', () => {
  for (const v of [':6893', '192.168.8.2:6893', '[::]:6893', '[fd00::1]:443'])
    assert.equal(validListen(v), true, v);
  for (const v of ['', ':0', ':65536', 'bad:22', 'http://evil:80', '1.2.3.4:9;id', '[foo]:80'])
    assert.equal(validListen(v), false, v);
  assert.equal(panelUrl(':6893','192.168.8.2'), 'http://192.168.8.2:6893/');
  assert.equal(panelUrl('[::]:6893','fd00::2'), 'http://[fd00::2]:6893/');
  assert.equal(panelUrl('127.0.0.1:6893','192.168.8.2'), null);
});
test('ACL permits only named Fonu methods; links and menu match', () => {
  const acl = JSON.parse(read('luci/usr/share/rpcd/acl.d/luci-app-fonu.json'))['luci-app-fonu'];
  assert.deepEqual(acl.read.ubus, {'luci.fonu':['status']});
  assert.deepEqual(acl.write.ubus, {'luci.fonu':['start','stop','restart','enable','disable']});
  const menu = JSON.parse(read('luci/usr/share/luci/menu.d/luci-app-fonu.json'));
  assert.equal(menu['admin/services/fonu'].action.path, 'fonu/overview');
  assert.match(js, /https:\/\/muxui\.com\/projects\/fonu/);
  assert.match(js, /https:\/\/github\.com\/O96u\/Fonu/);
  assert.match(read('fonu.config'), /option enabled '1'/);
  assert.doesNotMatch(read('luci/usr/libexec/rpcd/luci.fonu'), /\beval\b/);
});

test('separate address and port map to original UCI listener', () => {
  assert.equal(splitListen(':6893').host, '0.0.0.0');
  assert.equal(splitListen('[fd00::1]:443').port, '443');
  assert.equal(joinListen('0.0.0.0','6893'), ':6893');
  assert.equal(joinListen('fd00::1','443'), '[fd00::1]:443');
  assert.equal(joinListen('192.168.8.2','9000'), '192.168.8.2:9000');
  assert.equal(panelUrl('192.168.8.2:9000','router.lan'), 'http://192.168.8.2:9000/');
});
test('data directory accepts dedicated persistent paths and rejects unsafe paths', () => {
  for (const p of ['/etc/fonu','/mnt/storage/fonu','/srv/fonu','/opt/fonu'])
    assert.equal(validDataDir(p), true, p);
  for (const p of ['/','/etc','/tmp/fonu','/var/run/fonu','/mnt/../etc','/mnt//foo','relative','/usr/bin','/mnt/foo\nbar'])
    assert.equal(validDataDir(p), false, p);
});
test('single native section contains the requested controls', () => {
  for (const label of ['服务状态','管理后台地址','管理后台','相关链接','服务控制','启用服务','开机自启','管理后台端口','管理监听地址','数据目录'])
    assert.ok(js.includes(label), label);
  assert.match(js, /port\.write = host\.write/);
  assert.match(js, /type': 'checkbox'/);
  assert.match(js, /s\.option\(form\.Value, 'data_dir'/);
});
