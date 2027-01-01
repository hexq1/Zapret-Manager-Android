/* StressOzz 2026 · Apache-2.0 · Web 5.153 · Android changes by hexq1, 2026-12-29 */
'use strict';
var K_SID = 'zmw.sid', K_THEME = 'zmw.theme', K_USER = 'zmw.user', K_NOTE = 'zmw.note', K_ANIM = 'zmw.anim', K_ANIMFOR = 'zmw.animfor', K_NAV = 'zmw.nav', K_LOOK = 'zmw.look';

function store(kind) {
	try { return kind === 'local' ? window.localStorage : window.sessionStorage; } catch (e) { return null; }
}
function sget(k) {
	var v = null;
	try { var s = store('session'); v = s && s.getItem(k); } catch (e) {}
	if (v) return v;
	try { var l = store('local'); v = l && l.getItem(k); } catch (e) {}
	return v || null;
}
function sset(k, v, persist) {
	['session', 'local'].forEach(function (kind) {
		try {
			var s = store(kind); if (!s) return;
			if (v == null || (kind === 'local') !== !!persist) s.removeItem(k);
			else s.setItem(k, v);
		} catch (e) {}
	});
}
function isNode(x) { return x != null && typeof x === 'object' && typeof x.nodeType === 'number'; }
function isObj(x) { return x != null && typeof x === 'object' && !Array.isArray(x) && !isNode(x); }
function typeOf(x) { return x === null ? 'null' : Array.isArray(x) ? 'array' : typeof x; }

function domAttr(node, attrs) {
	for (var k in attrs) {
		if (!Object.prototype.hasOwnProperty.call(attrs, k)) continue;
		var v = attrs[k];
		if (v == null) continue;
		if (typeof v === 'function') node.addEventListener(k, v);
		else if (typeof v === 'object') node.setAttribute(k, JSON.stringify(v));
		else node.setAttribute(k, v);
	}
}

function domAppend(node, ch) {
	if (Array.isArray(ch)) {
		for (var i = 0; i < ch.length; i++) {
			var c = ch[i];
			if (isNode(c)) node.appendChild(c);
			else if (Array.isArray(c)) domAppend(node, c);
			else if (c != null) node.appendChild(document.createTextNode(String(c)));
		}
	}
	else if (typeof ch === 'function') domAppend(node, ch(node));
	else if (isNode(ch)) node.appendChild(ch);
	else if (ch != null) node.textContent = String(ch);
}

function E(tag, attrs, data) {
	var node;
	if (isNode(tag)) node = tag;
	else if (Array.isArray(tag)) {
		node = document.createDocumentFragment();
		domAppend(node, tag);
		return node;
	}
	else if (typeof tag === 'string' && tag.charAt(0) === '<') {
		var t = document.createElement('template');
		t.innerHTML = tag.trim();
		node = t.content.firstChild;
	}
	else node = document.createElement(tag);
	if (attrs != null && !isObj(attrs)) { data = attrs; attrs = null; }
	if (attrs) domAttr(node, attrs);
	if (data !== undefined) domAppend(node, data);
	return node;
}
var modalEl = null;
var ui = {
	addNotification: function (title, content, cls) {
		var txt = (title ? title + ': ' : '') + (isNode(content) ? content.textContent : (content || ''));
		toast(txt, /danger|error/.test(cls || '') ? 'error' : (/warning/.test(cls || '') ? 'warning' : 'info'));
		return null;
	},
	showModal: function (title, children) {
		ui.hideModal();
		modalEl = E('div', { 'class': 'zmw-modal-wrap' }, [
			E('div', { 'class': 'zmw-modal' }, [ title ? E('h3', {}, [ title ]) : null, E('div', {}, children) ])
		]);
		document.body.appendChild(modalEl);
		requestAnimationFrame(function () { modalEl && modalEl.classList.add('zmw-in'); });
		return modalEl;
	},
	hideModal: function () { if (modalEl) { modalEl.remove(); modalEl = null; } },
};
var ICONS = {
	dashboard: '<rect x="3" y="3" width="7.5" height="9" rx="2"/><rect x="13.5" y="3" width="7.5" height="5.5" rx="2"/><rect x="13.5" y="11.5" width="7.5" height="9.5" rx="2"/><rect x="3" y="15" width="7.5" height="6" rx="2"/>',
	shield: '<path d="M12 3l7.5 3v5.6c0 4.6-3.2 8.4-7.5 9.4-4.3-1-7.5-4.8-7.5-9.4V6L12 3z"/><path d="M8.8 12.2l2.2 2.2 4.3-4.4"/>',
	bolt: '<path d="M13.2 2.8L5 13.5h6.2l-1.1 7.7 8.4-10.9h-6.3l1-7.5z"/>',
	adblock: '<path d="M12 3l7.5 3v5.6c0 4.6-3.2 8.4-7.5 9.4-4.3-1-7.5-4.8-7.5-9.4V6L12 3z"/><circle cx="12" cy="11.6" r="4.3"/><path d="M9 8.6l6 6"/>',
	list: '<path d="M8.5 6.5h11.5M8.5 12h11.5M8.5 17.5h11.5"/><circle cx="4.3" cy="6.5" r="1"/><circle cx="4.3" cy="12" r="1"/><circle cx="4.3" cy="17.5" r="1"/>',
	globe: '<circle cx="12" cy="12" r="9"/><path d="M3.5 9h17M3.5 15h17M12 3c2.6 2.6 3.8 5.6 3.8 9s-1.2 6.4-3.8 9c-2.6-2.6-3.8-5.6-3.8-9S9.4 5.6 12 3z"/>',
	send: '<path d="M21 3.5L3.5 10.3l6.7 2.8 2.8 6.9L21 3.5z"/><path d="M10.2 13.1l4.6-4.6"/>',
	layers: '<path d="M12 3.2l9 4.9-9 4.9-9-4.9 9-4.9z"/><path d="M3 12.3l9 4.9 9-4.9"/><path d="M3 16.4l9 4.9 9-4.9"/>',
	play: '<rect x="2.5" y="5" width="19" height="14" rx="4.5"/><path d="M10.2 9.3v5.4l4.6-2.7-4.6-2.7z"/>',
	cpu: '<rect x="6" y="6" width="12" height="12" rx="2.5"/><rect x="9.5" y="9.5" width="5" height="5" rx="1"/><path d="M9.5 2.5v3.5M14.5 2.5v3.5M9.5 18v3.5M14.5 18v3.5M2.5 9.5H6M2.5 14.5H6M18 9.5h3.5M18 14.5h3.5"/>',
	logout: '<path d="M14.5 4h3a2.5 2.5 0 0 1 2.5 2.5v11a2.5 2.5 0 0 1-2.5 2.5h-3"/><path d="M10 16.5L5.5 12 10 7.5M5.5 12H15"/>',
	sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M4.6 4.6l1.4 1.4M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4L6 18M18 6l1.4-1.4"/>',
	moon: '<path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5a8.5 8.5 0 1 0 10.7 10.7z"/>',
	ink: '<rect x="3.5" y="3.5" width="13" height="13" rx="1.5"/><path d="M8 20.5h12.5V8"/>',
	bento: '<rect x="3.5" y="3.5" width="10" height="10" rx="2.5"/><rect x="15.5" y="3.5" width="5" height="10" rx="2"/><rect x="3.5" y="15.5" width="5" height="5" rx="2"/><rect x="10.5" y="15.5" width="10" height="5" rx="2"/>',
	brush: '<path d="M18.6 3.4a2.1 2.1 0 0 1 3 3L13 15l-4-4z"/><path d="M8.6 13.5c-2.2 0-4 1.8-4 4 0 1.3-.8 2.3-2.1 3 1.1.4 2.3.6 3.5.6 3.1 0 5.6-2.3 5.6-5z"/>',
	retro: '<rect x="3" y="4" width="18" height="16"/><path d="M3 8.5h18M16 6.2h3"/>',
	depth: '<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9z"/><path d="M12 12l8-4.5M12 12v9M12 12L4 7.5"/>',
	graphite: '<path d="M4.5 17a8 8 0 1 1 15 0"/><path d="M12 13l3.8-3.8"/><circle cx="12" cy="13" r="1.2"/>',
	oled: '<circle cx="12" cy="12" r="8.5"/><path d="M12 3.5a8.5 8.5 0 0 0 0 17z" fill="currentColor"/>',
	traffic: '<path d="M7 4v14M3.5 14.5L7 18l3.5-3.5"/><path d="M17 20V6M13.5 9.5L17 6l3.5 3.5"/>',
	neon: '<path d="M13 2L4 14h7l-1 8 9-12h-7z"/>',
	contrast: '<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M20 7v10a3 3 0 0 1-3 3H7z" fill="currentColor" stroke="none"/>',
	metro: '<circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="12" r="2.5"/><path d="M8.5 12h7M6 3v6.5M18 14.5V21"/>',
	synth: '<path d="M3 15h18M5 19h14M8 23h8"/><path d="M6 15a6 6 0 0 1 12 0"/>',
	noir: '<path d="M4 14c2-5 14-5 16 0"/><path d="M2 14h20"/><path d="M8 9.5l1-4.5h6l1 4.5"/>',
	wave: '<path d="M3 12h2l2-5 3 11 3-14 3 10 2-4h3"/>',
	animoff: '<circle cx="12" cy="12" r="8.5"/><path d="M6 18L18 6"/>',
	stars: '<circle cx="5" cy="7" r="1.6"/><circle cx="12" cy="4.5" r="1.6"/><circle cx="19" cy="9" r="1.6"/><circle cx="8" cy="17" r="1.6"/><circle cx="17" cy="18.5" r="1.6"/><path d="M6.5 7.6l3.9 3M12.6 6l5.6 2.3M9.1 15.8l2.3-4.6M18.4 10.6l-1.1 6.3M9.6 17.4l5.8 1"/><circle cx="12" cy="11" r="1.4"/>',
	matrix: '<path d="M6 3v5M6 12v3M6 19v2M12 3v2M12 9v7M12 20v1M18 3v8M18 15v3"/>',
	palette: '<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.8-.8 1.8-1.7 0-.5-.2-.9-.5-1.2-.3-.3-.5-.7-.5-1.2 0-.9.8-1.7 1.7-1.7H16a5 5 0 0 0 5-5C21 6.6 17 3 12 3z"/><circle cx="7.5" cy="11" r="1.2"/><circle cx="10.5" cy="7" r="1.2"/><circle cx="15.5" cy="7.5" r="1.2"/>',
	refresh: '<path d="M20 11.5A8 8 0 0 0 5.6 6.8L4 8.5"/><path d="M4 4v4.5h4.5"/><path d="M4 12.5a8 8 0 0 0 14.4 4.7l1.6-1.7"/><path d="M20 20v-4.5h-4.5"/>',
	menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
	close: '<path d="M6 6l12 12M18 6L6 18"/>',
	external: '<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
	eye: '<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/>',
	gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>',
	navChev: '<path d="M6 9.5l6 6 6-6"/>',
	eyeOff: '<path d="M3 3l18 18"/><path d="M10.6 5.6A10 10 0 0 1 12 5.5c6 0 9.5 6.5 9.5 6.5a17 17 0 0 1-3.1 3.9M6.2 6.9C3.9 8.6 2.5 12 2.5 12S6 18.5 12 18.5c1.7 0 3.2-.5 4.5-1.2"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/>',
	user: '<circle cx="12" cy="8" r="4"/><path d="M4 20.5c1.3-3.8 4.3-5.5 8-5.5s6.7 1.7 8 5.5"/>',
	lock: '<rect x="4.5" y="10.5" width="15" height="10" rx="2.5"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3"/>',
	arrow: '<path d="M5 12h14M13 6l6 6-6 6"/>',
	alert: '<path d="M12 3.5l9.5 16.5h-19L12 3.5z"/><path d="M12 10v4.5M12 17.3v.2"/>',
	fork: '<path d="M4.2 3.6 8.6 7.6Q12 6.6 15.4 7.6L19.8 3.6Q20.9 8.4 19.1 11.8L20.4 13.1Q16.6 14.6 14.5 18.6Q12 21.4 9.5 18.6Q7.4 14.6 3.6 13.1L4.9 11.8Q3.1 8.4 4.2 3.6Z" stroke-linejoin="round"/><path d="M8.3 11.9 10.1 12.8M15.7 11.9 13.9 12.8"/><circle cx="12" cy="17.3" r=".9" fill="currentColor" stroke="none"/>',
	route: '<circle cx="6" cy="18.5" r="2.2"/><circle cx="18" cy="5.5" r="2.2"/><path d="M8.2 18.5h7.3a3.3 3.3 0 0 0 0-6.6h-7a3.3 3.3 0 0 1 0-6.6h7.3"/>',
	shovel: '<path d="M8.2 2.6H15.8"/><path d="M12 2.6V13.4"/><path d="M7.9 13.4h8.2v3.8c0 2.2-2 3.8-4.1 4.6-2.1-.8-4.1-2.4-4.1-4.6z"/>',
	tunnel: '<path d="M3 20V11a9 9 0 0 1 18 0v9"/><path d="M7 20v-8a5 5 0 0 1 10 0v8"/><path d="M3 20h18"/>',
	terminal: '<rect x="3" y="4.5" width="18" height="15" rx="2.2"/><path d="M7 9.5l3 2.5-3 2.5M12.5 15h4.5"/>',
	phone: '<rect x="6.5" y="2.5" width="11" height="19" rx="2.6"/><path d="M10.5 18.5h3"/><path d="M9.6 9.4a3.4 3.4 0 0 1 4.8 0M8.2 7.6a5.4 5.4 0 0 1 7.6 0"/><circle cx="12" cy="11.8" r=".9" fill="currentColor"/>',
	activity: '<path d="M3 12.5h3.8l2.4-6.5 4.3 13 2.6-6.5H21"/>',
	clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
	sliders: '<path d="M4 6.5h9M17 6.5h3M4 12h3M11 12h9M4 17.5h11M19 17.5h1"/><circle cx="15" cy="6.5" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="17.5" r="2"/>',
	trash: '<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l1 12.5h9l1-12.5"/><path d="M10 11v5.5M14 11v5.5"/>',
	info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5"/><path d="M12 7.7v.1"/>',
	archive: '<rect x="3.5" y="4" width="17" height="4.5" rx="1.5"/><path d="M5.5 8.5v10a1.5 1.5 0 0 0 1.5 1.5h10a1.5 1.5 0 0 0 1.5-1.5v-10"/><path d="M10 12.5h4"/>',
	anarchy: '<circle cx="12" cy="12.8" r="7.3"/><path d="M12 2.2L4.2 21.8M12 2.2l7.8 19.6M3.6 14.6h16.8"/>',
	heart: '<path d="M12 20s-7-4.4-9-9.2C1.7 7.6 3.6 4.5 6.8 4.5c2 0 3.5 1.1 5.2 3 1.7-1.9 3.2-3 5.2-3 3.2 0 5.1 3.1 3.8 6.3C19 15.6 12 20 12 20z"/>',
	rocket: '<path d="M12 2.5c2.9 2.1 4.3 5.3 4.3 9.2V16H7.7v-4.3c0-3.9 1.4-7.1 4.3-9.2z"/><circle cx="12" cy="9.3" r="1.7"/><path d="M7.7 12.2L5 14.6V18l2.7-2M16.3 12.2l2.7 2.4V18l-2.7-2"/><path d="M10.2 18.5 12 21.5l1.8-3"/>',
	rprev: '<path d="M18.5 6.3v11.4L10.2 12z" fill="currentColor" stroke="none"/><path d="M6.5 6.2v11.6"/>',
	rnext: '<path d="M5.5 6.3v11.4L13.8 12z" fill="currentColor" stroke="none"/><path d="M17.5 6.2v11.6"/>',
	rplay: '<path d="M8.2 5.6v12.8L18.6 12z" fill="currentColor" stroke="none"/>',
	rstop: '<rect x="7" y="7" width="10" height="10" rx="2" fill="currentColor" stroke="none"/>',
	rswap: '<path d="M4.5 8.5h14"/><path d="M15 5l3.5 3.5L15 12"/><path d="M19.5 15.5h-14"/><path d="M9 12l-3.5 3.5L9 19"/>',
	rstar: '<path d="M12 3.6l2.55 5.17 5.7.83-4.13 4.02.98 5.68L12 16.62l-5.1 2.68.98-5.68-4.13-4.02 5.7-.83z"/>',
	radio: '<rect x="3" y="8.5" width="18" height="11.5" rx="3"/><path d="M7.5 8.5l9-4.5"/><circle cx="15.5" cy="14.2" r="2.5"/><path d="M6.8 12.7h3M6.8 15.7h3"/>',
	telegram: '<path d="M21 4.5L2.8 11.4c-.8.3-.8 1.4 0 1.7l4.4 1.5 1.7 5.3c.2.7 1.1.9 1.6.4l2.5-2.4 4.6 3.4c.6.4 1.4.1 1.6-.6L22.3 5.8c.2-.9-.6-1.6-1.3-1.3z"/><path d="M7.3 14.6l10-6.6-7.4 8"/>'
};

function icon(name, cls) {
	var s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
	s.setAttribute('viewBox', '0 0 24 24');
	s.setAttribute('fill', 'none');
	s.setAttribute('stroke', 'currentColor');
	s.setAttribute('stroke-width', '1.8');
	s.setAttribute('stroke-linecap', 'round');
	s.setAttribute('stroke-linejoin', 'round');
	s.setAttribute('aria-hidden', 'true');
	s.setAttribute('class', 'zmw-i' + (cls ? ' ' + cls : ''));
	s.innerHTML = ICONS[name] || '';
	return s;
}

var logoSeq = 0;
function logo(cls) {
	var id = 'zmwz' + (++logoSeq);
	return E('div', { 'class': 'zmw-logo' + (cls ? ' ' + cls : '') }, [
		E('<svg viewBox="0 0 1250 1250" aria-hidden="true">' +
			'<defs><linearGradient id="' + id + '" x1="0" y1="0" x2="0" y2="1">' +
			'<stop offset="0" stop-color="#00b6ff"/><stop offset="1" stop-color="#0090ff"/>' +
			'</linearGradient></defs>' +
			'<g fill="url(#' + id + ')" stroke="#0a0a0a" stroke-width="22" stroke-linejoin="miter">' +
			'<polygon points="455,170 1072,118 1215,25 688,615 25,1235 735,338 262,383"/>' +
			'<polygon points="1025,462 722,860 1215,800 1005,1022 315,1095"/>' +
			'</g></svg>')
	]);
}

function toast(message, kind, duration) {
	var c = document.getElementById('zm-toast-container');
	if (!c) { c = E('div', { id: 'zm-toast-container' }); document.body.appendChild(c); }
	var el = E('div', { 'class': 'zm-toast zm-toast-' + (kind || 'info') }, [
		E('span', { 'class': 'zm-toast-icon' }),
		E('span', { 'class': 'zm-toast-text' }, [ message ])
	]);
	Array.prototype.slice.call(c.children).forEach(function (o) { if (o !== el && o._zmText === String(message)) o.remove(); });
	el._zmText = String(message);
	c.appendChild(el);
	if (window.zmToastFit) window.zmToastFit();
	requestAnimationFrame(function () { el.classList.add('zm-toast-show'); });
	var hide = function () {
		el.classList.remove('zm-toast-show');
		setTimeout(function () { el.remove(); }, 250);
	};
	el.addEventListener('click', hide);
	setTimeout(hide, duration || (kind === 'error' ? 12000 : 6000));
}
var mqDark = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
var THEMES = [
	{ id: 'micro', name: 'Светлая', ico: 'sun', fonts: 'Onest:wght@400;500;600;700', color: '#f4f5f8' },
	{ id: 'light', name: 'Лёгкая', ico: 'sun' },
	{ id: 'ink', name: 'Контур', ico: 'ink' },
	{ id: 'metro', name: 'Метро', ico: 'metro', fx: true, fonts: 'Onest:wght@400;500;600;700', color: '#f4f4f2' },
	{ id: 'bento', name: 'Бенто', ico: 'bento', fonts: 'Onest:wght@400;500;600;700&family=Unbounded:wght@600;800', color: '#efebe4' },
	{ id: 'retro', name: 'Ретро 98', ico: 'retro', color: '#008080' },
	{ id: 'dark', name: 'Тёмная', ico: 'moon', dark: true },
	{ id: 'contrast', name: 'Контраст', ico: 'contrast', dark: true, fx: 'warp', fonts: 'Manrope:wght@400;500;600;700;800&family=JetBrains+Mono:wght@400;500;700', color: '#0a0d13' },
	{ id: 'depth', name: 'Объём 3D', ico: 'depth', dark: true, fonts: 'Onest:wght@400;500;600;700&family=Unbounded:wght@600;800', color: '#0a0e18' },
	{ id: 'oled', name: 'OLED', ico: 'oled', dark: true, fonts: 'Inter:wght@400;500;600;700;800', color: '#000000' },
	{ id: 'matrix', name: 'Матрица', ico: 'matrix', dark: true, fx: true, fonts: 'Share+Tech+Mono', color: '#000000' },
	{ id: 'graphite', name: 'Графит', ico: 'graphite', dark: true, fonts: 'Space+Grotesk:wght@400;500;700', color: '#141416' },
	{ id: 'neon', name: 'Неон', ico: 'neon', dark: true, fx: true, fonts: 'Exo+2:wght@400;500;600;700&family=Russo+One', color: '#07060f' },
	{ id: 'noir', name: 'Нуар', ico: 'noir', dark: true, fx: true, fonts: 'Oswald:wght@400;500;600&family=Playfair+Display:wght@600;700', color: '#0b0b0b' },
	{ id: 'synth', name: 'Синтвейв', ico: 'synth', dark: true, fx: true, fonts: 'Exo+2:ital,wght@0,400;0,500;0,600;0,700;1,800', color: '#12062b' },
];
function themeById(id) { return THEMES.filter(function (x) { return x.id === id; })[0]; }
function themePref() { var t = sget(K_THEME); if (t === 'blocks' || t === 'minimal') { t = t === 'blocks' ? 'contrast' : 'micro'; sset(K_THEME, t, true); } return themeById(t) ? t : 'auto'; }
function applyTheme() {
	var t = themeBase();
	var h = document.documentElement;
	var th = themeById(t) || THEMES[0];
	h.setAttribute('data-theme', t);
	h.classList.toggle('zm-theme-dark', !!th.dark);
	h.setAttribute('data-zm-theme-checked', '1');
	var mc = document.querySelector('meta[name="theme-color"]');
	if (mc) mc.setAttribute('content', th.color || (t === 'dark' ? '#0a0c12' : t === 'ink' ? '#ffffff' : '#f3f5fa'));
	var cur = themeById(themeEffective()) || th;
	Array.prototype.forEach.call(document.querySelectorAll('.zmw-theme-toggle'), function (b) {
		b.innerHTML = '';
		b.appendChild(icon('palette'));
		b.title = 'Тема оформления: ' + cur.name;
		b.setAttribute('aria-label', 'Тема оформления');
		b.setAttribute('aria-haspopup', 'menu');
	});
}
var themeMenuEl = null;
function closeThemeMenu() {
	if (!themeMenuEl) return;
	themeMenuEl.remove();
	themeMenuEl = null;
	themeMenuBtn = null;

	window.removeEventListener('resize', placeThemeMenu);
	document.removeEventListener('click', themeMenuOutside, true);
	document.removeEventListener('keydown', themeMenuKey, true);
}
var themeMenuBtn = null;
function placeThemeMenu() {
	var m = themeMenuEl, b = themeMenuBtn, pad = 8, vw, vh, r, w, top, left;
	if (!m) return;
	vw = document.documentElement.clientWidth || window.innerWidth;
	vh = window.innerHeight;
	r = b && b.isConnected ? b.getBoundingClientRect() : { top: 0, bottom: 56, right: vw - pad };
	m.style.right = 'auto';
	m.style.width = vw <= 480 ? (vw - pad * 2) + 'px' : '';
	w = m.offsetWidth;
	left = vw <= 480 ? pad : Math.min(Math.max(pad, Math.round(r.right - w)), vw - w - pad);
	top = Math.round(r.bottom + 8);
	m.style.left = Math.max(pad, left) + 'px';
	m.style.top = top + 'px';
	m.style.maxHeight = Math.max(200, vh - top - pad) + 'px';
}
function themeMenuOutside(e) { if (themeMenuEl && !themeMenuEl.contains(e.target) && !(e.target.closest && e.target.closest('.zmw-theme-toggle'))) closeThemeMenu(); }
function themeMenuKey(e) { if (e.key === 'Escape') closeThemeMenu(); }
function toggleTheme(ev) {
	var btn = ev && ev.currentTarget;
	if (themeMenuEl) { closeThemeMenu(); return; }
	var cur = themePref();
	var items = [ E('div', { 'class': 'zmw-theme-group' }, [ 'Тема оформления' ]) ];
	THEMES.forEach(function (t) { items.push(themeOpt(t, cur)); });
	themeMenuEl = E('div', { 'class': 'zmw-theme-menu', 'role': 'menu' }, items);
	function themeOpt(t, cur) {
		return E('button', {
			'type': 'button', 'role': 'menuitemradio', 'aria-checked': t.id === cur ? 'true' : 'false',
			'class': 'zmw-theme-opt' + (t.id === cur ? ' zmw-on' : ''),
			'click': function (e) { e.stopPropagation(); closeThemeMenu(); if (t.id !== cur) setTheme(t.id); }
		}, [ icon(t.ico), E('span', {}, [ t.name ]), E('span', { 'class': 'zmw-theme-mark' }) ]);
	}
	document.body.appendChild(themeMenuEl);
	themeMenuBtn = btn || null;
	placeThemeMenu();
	setTimeout(function () {
		document.addEventListener('click', themeMenuOutside, true);
		document.addEventListener('keydown', themeMenuKey, true);
		window.addEventListener('resize', placeThemeMenu);
	}, 0);
}

var ROUTES = [
	{ id: 'dashboard', title: 'Дашборд', sub: 'Состояние всех компонентов', icon: 'dashboard', group: 'Обзор' },
	{ id: 'backup', title: 'Резервная копия', sub: 'Сохранение и возврат настроек', icon: 'archive', group: 'Сервис', view: 'system', part: 'backup' },
	{ id: 'monitor', title: 'Монитор ресурсов', sub: 'Процессор, память и процессы', icon: 'activity', group: 'Сервис' },
];
var ROUTE_BY_ID = {};
ROUTES.forEach(function (r) { ROUTE_BY_ID[r.id] = r; });

function currentRoute() {
	var id = (location.hash || '').replace(/^#\/?/, '').split(/[/?]/)[0];
	return ROUTE_BY_ID[id] ? id : 'dashboard';
}

var root, shell = null, viewEl, titleEl, subEl, navLinks = {}, navDots = {}, deviceEl, verEl, updateEl, memEl, shellZm = null;

var NAV_LOCK = {dashboard:1, packages:1};
var PAGES_OFF = navParse(sget('zmw.pgoff')), navHidden = navParse(sget(K_NAV)), navEdit = null, navSaving = false, navGroups = [], navGear = null, navNav = null, navHealth = null;
var K_NAVFOLD = 'zmw.navfold', navFold = (function () { var o = {}; try { (JSON.parse(sget(K_NAVFOLD) || '[]') || []).forEach(function (k) { if (typeof k === 'string') o[k] = 1; }); } catch (e) {} return o; })();
function navFoldSet(g, shut) {
	if (shut) navFold[g.key] = 1; else delete navFold[g.key];
	var keys = Object.keys(navFold);
	sset(K_NAVFOLD, keys.length ? JSON.stringify(keys) : null, true);
	navFoldPaint();
}
function navFoldPaint() {
	var edit = !!navEdit, cur = currentRoute(), RANK = { 'zmw-stop': 4, 'zmw-part': 3, 'zmw-on': 2, 'zmw-idle': 1 };
	navGroups.forEach(function (g) {
		if (!g.fold) return;
		var shut = !edit && !!navFold[g.key], n = 0, best = '', inside = false;
		g.ids.forEach(function (id) {
			var a = navLinks[id]; if (!a) return;
			var keep = id === cur || id === 'thanks', hide = shut && !keep && !a.hidden;
			if (shut && keep && !a.hidden) inside = true;
			a.classList.toggle('zmw-nav-folded', hide);
			if (hide) a.setAttribute('aria-hidden', 'true'); else a.removeAttribute('aria-hidden');
			if (!hide) return;
			n++;
			var c = a._dot ? a._dot.className.replace('zmw-nav-dot', '').trim() : '';
			if (c && (!best || (RANK[c] || 0) > (RANK[best] || 0))) best = c;
		});
		g.el.classList.toggle('zmw-nav-shut', shut);
		g.el.setAttribute('aria-expanded', shut ? 'false' : 'true');
		g.el.title = edit ? '' : (shut ? 'Развернуть' : 'Свернуть') + ' «' + g.name + '»' + (shut && n ? ' · скрыто разделов: ' + n : '');
		g.sum.hidden = !shut || !n;
		g.cnt.textContent = String(n);
		g.cnt.hidden = inside && n === 0;
		g.dot.className = 'zmw-nav-dot' + (best ? ' ' + best : '');
		g.dot.title = best ? 'В свёрнутой группе есть раздел: ' + DOT_TEXT[{ 'zmw-on': 1, 'zmw-stop': 2, 'zmw-part': 3, 'zmw-idle': 4 }[best]] : '';
	});
}
function navFoldInit(g) {
	g.fold = true;
	g.dot = E('span', { 'class': 'zmw-nav-dot' });
	g.cnt = E('span', { 'class': 'zmw-nav-gcnt' });
	g.sum = E('span', { 'class': 'zmw-nav-gsum', 'hidden': '' }, [ g.dot, g.cnt ]);
	var chev = E('span', { 'class': 'zmw-nav-chev', 'aria-hidden': 'true' }, [ icon('navChev') ]);
	g.el.classList.add('zmw-nav-foldable');
	g.el.setAttribute('role', 'button');
	g.el.setAttribute('tabindex', '0');
	g.el.insertBefore(chev, g.el.firstChild.nextSibling);
	g.el.insertBefore(g.sum, chev);
	function go(ev) { if (navEdit) return; if (ev) ev.preventDefault(); navFoldSet(g, !navFold[g.key]); }
	g.el.addEventListener('click', function (ev) { if (ev.target.closest && ev.target.closest('.zmw-nav-gear')) return; go(ev); });
	g.el.addEventListener('keydown', function (ev) { if (ev.target !== g.el) return; if (ev.key === 'Enter' || ev.key === ' ') go(ev); else if (ev.key === 'ArrowLeft' && !navFold[g.key]) go(ev); else if (ev.key === 'ArrowRight' && navFold[g.key]) go(ev); });
}
function navParse(v) { var o = {}; String(v || '').split(/[\s,]+/).forEach(function (k) { if (/^[a-z0-9_-]{1,64}$/.test(k) && !NAV_LOCK[k]) o[k] = 1; }); return o; }
function navList(o) { return ROUTES.map(function (r) { return r.id; }).filter(function (k) { return o[k]; }); }
function navCount() { return navList(navHidden).length; }
function navApply() {
	var edit = !!navEdit, cur = edit ? navEdit : navHidden;
	if (navNav) navNav.classList.toggle('zmw-nav-editing', edit);
	ROUTES.forEach(function (r) {
		var a = navLinks[r.id]; if (!a) return;
		var off = !!cur[r.id];
		a.hidden = (!edit && off) || !!PAGES_OFF[r.id];
		a.classList.toggle('zmw-nav-off', edit && off);
		if (a._eye) { a._eye.innerHTML = ''; a._eye.appendChild(icon(off ? 'eyeOff' : 'eye')); a._eye.setAttribute('aria-pressed', off ? 'false' : 'true'); a._eye.title = off ? 'Показать в меню' : 'Скрыть из меню'; }
	});
	navGroups.forEach(function (g) { g.el.hidden = g.ids.every(function (k) { return PAGES_OFF[k] || (!edit && navHidden[k]); }); });
	navFoldPaint();
	if (navGear) {
		var n = navCount();
		navGear.classList.toggle('zmw-on', edit);
		navGear.classList.toggle('zmw-has', n > 0);
		navGear.title = edit ? 'Сохранить меню' : n ? 'Настроить меню · скрыто: ' + n : 'Настроить меню';
		navGear.setAttribute('aria-label', edit ? 'Готово' : 'Настроить меню');
		navGear.setAttribute('aria-expanded', edit ? 'true' : 'false');
	}
}
function navOpen() {
	if (navEdit) { navDone(); return; }
	navEdit = {}; Object.keys(navHidden).forEach(function (k) { navEdit[k] = 1; });
	navApply();
	if (navNav) navNav.scrollTop = 0;
}
function navToggle(id) {
	if (!navEdit || NAV_LOCK[id]) return;
	if (navEdit[id]) delete navEdit[id]; else navEdit[id] = 1;
	navApply();
}
function navAll() { if (navEdit) { navEdit = {}; navApply(); } }
function navDone() {
	if (!navEdit) return;
	var next = navEdit, was = navList(navHidden).join(' '), now = navList(next).join(' ');
	navEdit = null; navHidden = next;
	sset(K_NAV, now || null, true);
	navApply();
	if (was === now) return;
}
function buildShell() {
	var nav = E('nav', { 'class': 'zmw-nav', 'aria-label': 'Разделы' });
	var lastGroup = null;
	function navEdges() {
		var more = nav.scrollHeight - nav.clientHeight > 2;
		nav.classList.toggle('zmw-fade-t', more && nav.scrollTop > 2);
		nav.classList.toggle('zmw-fade-b', more && nav.scrollTop + nav.clientHeight < nav.scrollHeight - 2);
	}
	nav.addEventListener('scroll', navEdges, { passive: true });
	window.onresize = navEdges;
	setTimeout(navEdges, 0); setTimeout(navEdges, 600);
	navNav = nav; navGroups = [];
	ROUTES.forEach(function (r) {
		if (r.group !== lastGroup) {
			var gEl = E('div', { 'class': 'zmw-nav-group' }, [ E('span', { 'class': 'zmw-nav-gname' }, [ r.group ]) ]);
			if (!navGroups.length) {
				navGear = E('button', { 'class': 'zmw-nav-gear', 'type': 'button', 'aria-label': 'Настроить меню', 'aria-expanded': 'false', 'click': function (ev) { ev.preventDefault(); navOpen(); } }, [ icon('gear'), E('span', { 'class': 'zmw-nav-gear-done' }, [ 'Готово' ]), E('i', {}) ]);
				gEl.appendChild(navGear);
			}
			navGroups.push({ el: gEl, ids: [], key: r.group, name: r.group });
			nav.appendChild(gEl); lastGroup = r.group;
		}
		navGroups[navGroups.length - 1].ids.push(r.id);
		var dot = r.dot ? E('span', { 'class': 'zmw-nav-dot' }) : null;
		var tail = NAV_LOCK[r.id] ? E('span', { 'class': 'zmw-nav-lock' }, [ 'всегда' ]) : E('span', { 'class': 'zmw-nav-eye', 'role': 'switch', 'aria-label': 'Показывать «' + r.title + '» в меню' });
		var a = E('a', { 'class': 'zmw-nav-item', 'href': '#/' + r.id, 'data-route': r.id }, [
			E('span', { 'class': 'zmw-nav-ico' }, [ icon(r.icon) ]),
			E('span', { 'class': 'zmw-nav-label' }, [ r.title ]),
			dot,
			tail
		]);
		if (!NAV_LOCK[r.id]) a._eye = tail;
		a._dot = dot;
		a.addEventListener('click', function (ev) {
			if (navEdit) { ev.preventDefault(); navToggle(r.id); return; }
			closeDrawer();
		});
		navLinks[r.id] = a;
		if (dot) navDots[r.dot] = dot;
		nav.appendChild(a);
	});
	nav.appendChild(E('div', { 'class': 'zmw-nav-editfoot' }, [
		E('button', { 'class': 'zmw-nav-btn', 'type': 'button', 'click': function () { navAll(); } }, [ 'Показать все' ]),
		E('button', { 'class': 'zmw-nav-btn zmw-nav-btn-done', 'type': 'button', 'click': function () { navDone(); } }, [ 'Готово' ])
	]));
	navGroups.forEach(function (g) { if (g.ids.length > 1) navFoldInit(g); });
	navApply();

	deviceEl = E('div', { 'class': 'zmw-device' }, [
		E('span', { 'class': 'zmw-device-model' }, [ 'Android' ]),
		E('span', { 'class': 'zmw-device-sub' }, [ '' ])
	]);
	verEl = E('div', { 'class': 'zmw-brand-sub' }, [ 'by StressOzz' + ('5.153' ? ' · v' + '5.153' : '') ]);
	updateEl = E('a', { 'class': 'zmw-update', 'href': '#/dashboard', 'hidden': '' }, [ 'Доступно обновление' ]);
	memEl = E('div', { 'class': 'zmw-mem' });

	var side = E('aside', { 'class': 'zmw-side', 'id': 'zmw-side' }, [
		E('div', { 'class': 'zmw-brand' }, [
			logo(),
			E('div', { 'class': 'zmw-brand-text' }, [ E('div', { 'class': 'zmw-brand-name' }, [ 'Zapret ', E('b', {}, [ 'Manager' ]) ]), verEl ]),
			E('button', { 'class': 'zmw-icon-btn zmw-drawer-close', 'type': 'button', 'aria-label': 'Закрыть меню', 'click': closeDrawer }, [ icon('close') ])
		]),
		updateEl,
		nav,
		E('div', { 'class': 'zmw-side-foot' }, [
			deviceEl,
			memEl
		])
	]);

	titleEl = E('h1', { 'class': 'zmw-title' }, [ '' ]);
	subEl = E('div', { 'class': 'zmw-sub' }, [ '' ]);
	viewEl = E('main', { 'class': 'zmw-view', 'id': 'zmw-view' });

	var themeBtn = E('button', { 'class': 'zmw-icon-btn zmw-theme-toggle', 'type': 'button', 'click': toggleTheme });
	var top = E('header', { 'class': 'zmw-top' }, [
		E('button', { 'class': 'zmw-icon-btn zmw-burger', 'type': 'button', 'aria-label': 'Меню', 'click': openDrawer }, [ icon('menu') ]),
		E('div', { 'class': 'zmw-titles' }, [ titleEl, subEl ]),
		E('div', { 'class': 'zmw-top-actions' }, [
			E('button', { 'class': 'zmw-icon-btn', 'type': 'button', 'title': 'Обновить страницу', 'click': function (ev) {
				var b = ev.currentTarget; b.classList.add('zmw-spin'); setTimeout(function () { b.classList.remove('zmw-spin'); }, 700);
				route(true);
			} }, [ icon('refresh') ]),
			themeBtn,
		])
	]);

	shell = E('div', { 'class': 'zmw-shell' }, [
		side,
		E('div', { 'class': 'zmw-main' }, [ top, viewEl, E('footer', { 'class': 'zmw-foot' }, [ '' ]) ]),
		E('div', { 'class': 'zmw-scrim', 'click': closeDrawer })
	]);
	root.appendChild(shell);
	applyTheme();
}

function openDrawer() { document.body.classList.add('zmw-drawer-open'); }
function closeDrawer() { if (navEdit) navDone(); document.body.classList.remove('zmw-drawer-open'); }
function fmtSize(b) {
	if (!isFinite(b)) return '—';
	var u = [ 'Б', 'КБ', 'МБ', 'ГБ', 'ТБ' ], i = 0;
	while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
	return (b >= 100 || i === 0 ? Math.round(b) : b.toFixed(1).replace(/\.0$/, '')) + ' ' + u[i];
}
var memRows = {};
function memInsert(r) {
	var before = null;
	Object.keys(memRows).forEach(function (k) { var o = memRows[k]; if (o !== r && o.el.parentNode && o.order > r.order && (!before || o.order < before.order)) before = o; });
	memEl.insertBefore(r.el, before ? before.el : null);
}
function fmtPair(used, total) {
	var a = fmtSize(used), b = fmtSize(total), ua = a.split(' ')[1], ub = b.split(' ')[1];
	if (ua && ua === ub) return a.split(' ')[0] + ' / ' + b;
	var k = [ 'Б', 'КБ', 'МБ', 'ГБ', 'ТБ' ].indexOf(ub), v = k > 0 && isFinite(used) ? used / Math.pow(1024, k) : NaN;
	if (v >= 0.1) return (v >= 100 ? Math.round(v) : v.toFixed(1).replace(/\.0$/, '')) + ' / ' + b;
	if (isFinite(used) && used >= 10 * 1024) a = a.replace(/\.\d+ /, ' ');
	return a + ' / ' + b;
}
function memFit(v) {
	v.classList.remove('zmw-mem-fit');
	if (v.clientWidth && v.scrollWidth > v.clientWidth) v.classList.add('zmw-mem-fit');
}
function memRow(key, label, used, total) {
	var pct = total > 0 ? Math.max(0, Math.min(100, used / total * 100)) : 0;
	var r = memRows[key];
	if (!r) {
		r = memRows[key] = {
			el: E('div', { 'class': 'zmw-mem-row' }, [
				E('div', { 'class': 'zmw-mem-head' }, [ E('span', { 'class': 'zmw-mem-label' }, [ label ]), E('span', { 'class': 'zmw-mem-val' }) ]),
				E('div', { 'class': 'zmw-mem-bar' }, [ E('i') ])
			])
		};
		r.order = key === 'ram' ? 0 : key === 'flash' ? 1 : 2;
		memInsert(r);
	}
	r.el.querySelector('.zmw-mem-val').textContent = fmtPair(used, total);
	[].forEach.call(memEl.querySelectorAll('.zmw-mem-val'), memFit);
	var bar = r.el.querySelector('i');
	bar.style.width = pct.toFixed(1) + '%';
	r.el.classList.toggle('zmw-mem-hi', pct >= 85);
	r.el.classList.toggle('zmw-mem-mid', pct >= 65 && pct < 85);
	r.el.title = label + ': занято ' + fmtSize(used) + ' из ' + fmtSize(total) + ' (' + Math.round(pct) + '%)';
}
var DOT_TEXT = { 1: 'работает', 2: 'ошибка — не работает', 3: 'работает частично', 4: 'установлен, не запущен или не настроен' };

function logMinPref() {
	try { return localStorage.getItem('zm.log.min') === '1'; } catch (e) { return false; }
}

function logBar(logEl) {
	if (!logEl._zmBar) {
		var btn = document.createElement('button');
		btn.type = 'button';
		btn.className = 'zm-log-min';
		var sync = function() {
			var min = logEl.classList.contains('zm-log-collapsed');
			btn.textContent = min ? '▢' : '_';
			btn.title = min ? 'Развернуть вывод' : 'Свернуть вывод';
		};
		btn.addEventListener('click', function(ev) {
			ev.preventDefault();
			ev.stopPropagation();
			var min = !logEl.classList.contains('zm-log-collapsed');
			logEl.classList.toggle('zm-log-collapsed', min);
			try { localStorage.setItem('zm.log.min', min ? '1' : '0'); } catch (e) {}
			sync();
			logEl.scrollTop = logEl.scrollHeight;
		});
		var bar = document.createElement('div');
		bar.className = 'zm-log-bar';
		bar.appendChild(btn);
		logEl._zmBar = bar;
		logEl._zmSync = sync;
		if (logMinPref()) logEl.classList.add('zm-log-collapsed');
	}
	logEl._zmSync();
	return logEl._zmBar;
}

function renderLog(logEl, text) {
	// любой вывод сразу показываем: блок журнала больше не прячется
	if (logEl && String(text || '').trim() !== '') logEl.classList.add('zm-show');
	logEl.innerHTML = '';
	var lines = (text || '').split('\n');
	var finSeen = 0; // итог ещё не открыт: его открывает первый маркер ⇒
	if (lines.some(function(l) { return l !== ''; })) logEl.appendChild(logBar(logEl));
	lines.forEach(function(line) {
		if (line === '') return;
		var div = document.createElement('div');
		var m = line.match(/^(==>)\s?(.*)$/);
		if (m) {
			var arrow = document.createElement('span');
			arrow.className = 'zm-log-arrow';
			arrow.textContent = m[1] + ' ';
			div.appendChild(arrow);
			var msgSpan = document.createElement('span');
			var msg = m[2];
			if (/ОШИБКА|error|не удалось/i.test(msg)) msgSpan.className = 'zm-log-msg-error';
			else if (/Готово|успешно|примен[её]н|установлен|удал[её]н|сгенерирован|сохран[её]н|переключ[её]н|обновл[её]н|заверш[её]н/i.test(msg) && !/(^|[\s(«])не\s+(примен[её]н|установлен|удал[её]н|сгенерирован|сохран[её]н|переключ[её]н|обновл[её]н|заверш[её]н)/i.test(msg)) msgSpan.className = 'zm-log-msg-ok';
			else msgSpan.className = 'zm-log-msg-info';
			msgSpan.textContent = msg;
			div.appendChild(msgSpan);
		} else if (/^\s*Подождите/.test(line)) {
			div.className = 'zm-log-wait';
			div.textContent = line.replace(/^\s+/, '');
		} else if (/^\s*(ОШИБКА|\[FAIL\])/.test(line)) {
			div.className = 'zm-log-msg-error';
			div.textContent = line;
		} else if (/^\s*\[ OK \]/.test(line)) {
			div.className = 'zm-log-step zm-log-step-ok';
			div.textContent = line;
		} else if (/^\s*✓/.test(line)) {
			div.className = 'zm-log-step zm-log-step-ok';
			div.textContent = line;
		} else if (/^\s*✗/.test(line)) {
			div.className = 'zm-log-step zm-log-step-bad';
			div.textContent = line;
		} else if (/^\s*⇒/.test(line)) {
			div.className = 'zm-log-fin' + (finSeen++ ? '' : ' zm-log-fin-first');
			// Маркер и текст — разными span: ⇒ красится как ==> (циан), текст остаётся жёлтым
			var mkA = line.match(/^(\s*⇒\s?)([\s\S]*)$/);
			var mkAr = document.createElement('span');
			mkAr.className = 'zm-log-fin-arrow';
			mkAr.textContent = mkA[1];
			var mkTx = document.createElement('span');
			mkTx.className = 'zm-log-fin-text';
			mkTx.textContent = mkA[2];
			div.appendChild(mkAr);
			div.appendChild(mkTx);
		} else if (finSeen && /^\s*·/.test(line)) {
			div.className = 'zm-log-fin-sub';
			div.textContent = line;
		} else if (/^\s*[→↻]/.test(line)) {
			div.className = 'zm-log-step';
			div.textContent = line;
		} else if (/^\s+!/.test(line)) {
			div.className = 'zm-log-msg-warn';
			div.textContent = line;
		} else if (/^!!/.test(line)) {
			div.className = 'zm-log-msg-warn';
			div.textContent = line;
		} else {
			div.className = 'zm-log-code';
			div.textContent = line;
		}
		logEl.appendChild(div);
	});
	logEl.scrollTop = logEl.scrollHeight;
}

var _dockEl = null, _dockBars = [];

function dockEl() {
	if (!_dockEl || !document.body.contains(_dockEl)) {
		_dockEl = E('div', { 'class': 'zm-dock' });
		document.body.appendChild(_dockEl);
	}
	return _dockEl;
}

function dockCtx(ph) {
	var n = ph && ph.parentNode, depth = 0, h;
	while (n && n !== document.body && depth < 8) {
		h = n.querySelector && n.querySelector('h3, h4');
		if (h && h.textContent) return h.textContent.replace(/\s+/g, ' ').trim().slice(0, 40);
		n = n.parentNode; depth++;
	}
	return '';
}

function dockSync() {
	var dk = _dockEl, live = [];
	_dockBars.forEach(function(el) {
		var inPage = el.parentNode && el.parentNode !== dk && document.body.contains(el);
		if (inPage) {
			if (!el._zmPh) el._zmPh = E('span', { 'class': 'zm-dock-ph', 'style': 'display:none' });
			if (el._zmPh.nextSibling !== el) el.parentNode.insertBefore(el._zmPh, el);
		}
		var ph = el._zmPh, phIn = !!(ph && document.body.contains(ph));
		if (!phIn && !inPage) {
			if (dk && el.parentNode === dk) dk.removeChild(el);
			return;
		}
		live.push(el);
		var vis = phIn && ph.parentNode.getClientRects().length > 0;
		if (el._zmWant && vis && el.style.display !== 'none') {
			if (el.parentNode !== dockEl()) { dk = _dockEl; dk.appendChild(el); }
		} else if (dk && el.parentNode === dk) {
			if (phIn) ph.parentNode.insertBefore(el, ph.nextSibling); else dk.removeChild(el);
		}
	});
	_dockBars = live;
	if (!_dockEl) return;
	var shown = Array.prototype.filter.call(_dockEl.children, function(el) { return el.style.display !== 'none'; });
	var bars = shown.filter(function(el) { return !el._zmGlobal; });
	bars.forEach(function(el) {
		var c = bars.length > 1 ? dockCtx(el._zmPh) : '';
		if (c !== (el._zmCtx || '')) { el._zmCtx = c; if (el._zmRender) el._zmRender(); }
	});
	_dockEl.classList.toggle('zm-dock-on', shown.length > 0);
	var pad = shown.length ? (_dockEl.offsetHeight + 28) + 'px' : '';
	var padEl = document.querySelector('.zmw-main') || document.body;
	if (padEl !== document.body && document.body.style.paddingBottom) document.body.style.paddingBottom = '';
	if (padEl.style.paddingBottom !== pad) padEl.style.paddingBottom = pad;
	toastFit();
}

function dock(el, show) {
	el._zmWant = !!show;
	if (_dockBars.indexOf(el) < 0) _dockBars.push(el);
	dockSync();
	if (show && el.parentNode !== _dockEl) {
		el._zmTry = (el._zmTry || 0) + 1;
		if (el._zmTry < 15) setTimeout(function() { if (el._zmWant) dock(el, true); }, 300);
	} else el._zmTry = 0;
}

setInterval(dockSync, 600);
window.addEventListener('hashchange', function() { setTimeout(dockSync, 50); });

function toastContainer() {
	var c = document.getElementById('zm-toast-container');
	if (!c) {
		c = document.createElement('div');
		c.id = 'zm-toast-container';
		document.body.appendChild(c);
	}
	return c;
}

function toastFit() {
	var c = document.getElementById('zm-toast-container');
	if (!c) return;
	var vh = window.innerHeight, dt = vh;
	if (_dockEl && _dockEl.classList.contains('zm-dock-on')) {
		var r = _dockEl.getBoundingClientRect();
		if (r.height > 0 && r.top > 0) dt = r.top;
	}
	var room;
	if (document.body.classList.contains('zmw-body')) {
		var bot = dt < vh ? (vh - dt + 14) + 'px' : '';
		if (c.style.bottom !== bot) c.style.bottom = bot;
		room = dt - (dt < vh ? 14 : 28) - 16;
	} else {
		room = dt - 14 - c.getBoundingClientRect().top;
	}
	room = Math.max(90, Math.floor(room));
	c.style.maxHeight = room + 'px';
	while (c.children.length > 1 && c.scrollHeight > room) c.removeChild(c.firstChild);
}
window.zmToastFit = toastFit;


function busyToast(message, sub) {
	var container = toastContainer();
	var textEl = E('span', { 'class': 'zm-toast-main' }), subEl = E('span', { 'class': 'zm-toast-sub' });
	var el = E('div', { 'class': 'zm-toast zm-toast-busy', 'role': 'status' }, [
		E('span', { 'class': 'zm-toast-spin', 'aria-hidden': 'true' }),
		E('span', { 'class': 'zm-toast-text' }, [ textEl, subEl ])
	]);
	var closed = false;
	function put(m, s2) {
		textEl.textContent = String(m == null ? '' : m);
		subEl.textContent = s2 ? String(s2) : '';
		subEl.style.display = s2 ? '' : 'none';
	}
	put(message, sub);
	container.appendChild(el);
	toastFit();
	requestAnimationFrame(function() { el.classList.add('zm-toast-show'); });
	return {
		set: function(m, s2) {
			if (closed) return;
			put(m, s2);
			if (!el.parentNode) { toastContainer().appendChild(el); toastFit(); el.classList.add('zm-toast-show'); }
		},
		close: function() {
			if (closed) return;
			closed = true;
			el.classList.remove('zm-toast-show');
			setTimeout(function() { el.parentNode && el.parentNode.removeChild(el); }, 250);
		}
	};
}


function swRow(on, label, hint, click, disabled) {
	return E('div', { 'class': 'zm-swrow' + (disabled ? ' zm-swrow-off' : ''), 'click': function(ev) { if (!disabled && click) click(ev); } }, [
		E('div', { 'class': 'zm-switch' + (on ? ' zm-switch-on' : '') }, [ E('span') ]),
		E('div', { 'class': 'zm-swrow-text' }, [ E('div', { 'class': 'zm-swrow-label' }, label), hint ? E('div', { 'class': 'zm-hint' }, hint) : E([]) ])
	]);
}


function saveBar(o) {
	o = o || {};
	var el = E('div', { 'class': 'zm-savebar', 'style': 'display:none' });
	var state = { dirty: false, busy: false }, ap = null, drawn = null, busyT = null, busyW = null, lostAt = 0;
	var applyWord = /примен|включ/i.test(o.saveLabel || 'Сохранить и применить');
	function running() { return state.busy || !!ap; }
	function alive() {
		var ph = el._zmPh;
		return !!((el.parentNode && el.parentNode !== _dockEl && document.body.contains(el)) || (ph && document.body.contains(ph)));
	}
	function busyOff() {
		if (busyW) { clearInterval(busyW); busyW = null; }
		if (busyT) { busyT.close(); busyT = null; }
	}
	function visible() { return state.dirty && !running(); }
	function busySub() {
		var what = ((ap && ap.text) || state.text || '').replace(/^Есть несохранённые изменения:?\s*/, '').replace(/^Изменения:\s*/, '');
		if (/^\d+$/.test(what)) what = 'изменений: ' + what;
		return [ what, o.busyHint || '' ].filter(Boolean).join(' · ');
	}
	function paintBusy() {
		var here = alive();
		if (here) lostAt = 0; else if (!lostAt) lostAt = Date.now();
		if (!running() || (!here && (!(ap && ap.wait) || Date.now() - lostAt > 60000))) { busyOff(); return; }
		var ctx = el._zmCtx ? el._zmCtx + ': ' : '';
		var main = ctx + (o.busyText || (applyWord ? 'Применяем изменения…' : 'Сохраняем изменения…'));
		if (busyT) busyT.set(main, busySub()); else busyT = busyToast(main, busySub());
		if (!busyW) busyW = setInterval(paintBusy, 1000);
	}
	function render() {
		var vis = visible();
		var ctx = el._zmCtx ? el._zmCtx + ': ' : '';
		paintBusy();
		var key = [ vis, ctx, state.text, state.label ].join('\u0001');
		if (key === drawn) return;
		drawn = key;
		el.innerHTML = '';
		el.style.display = vis ? '' : 'none';
		el.classList.remove('zm-savebar-run', 'zm-savebar-done');
		if (!vis) return;
		el.appendChild(E('span', { 'class': 'zm-savebar-dot' }));
		el.appendChild(E('span', { 'class': 'zm-savebar-text' }, [ ctx + (state.text || o.text || 'Есть несохранённые изменения') ]));
		el.appendChild(E('div', { 'class': 'zm-savebar-btns' }, [
			E('button', { 'class': 'cbi-button', 'click': function() { if (o.onCancel) o.onCancel(); } }, o.cancelLabel || 'Отменить'),
			E('button', { 'class': 'cbi-button cbi-button-positive', 'click': save }, state.label || o.saveLabel || 'Сохранить и применить')
		]));
	}
	function place() {
		var show = visible();
		el._zmWant = show;
		if (show) setTimeout(function() { if (visible()) dock(el, true); }, 0);
		else dock(el, false);
	}
	function finish() {
		ap = null;
	}
	function giveUp(a) {
		if (ap !== a) return;
		ap = null;
		render(); place();
	}
	function save() {
		if (ap || state.busy) return;
		var a = ap = { t0: Date.now(), sawBusy: false, text: state.text, wait: false };
		render(); place();
		var r;
		try { r = o.onSave ? o.onSave() : undefined; } catch (e) { giveUp(a); throw e; }
		if (r === false) { giveUp(a); return; }
		if (r && typeof r.then === 'function') {
			a.wait = true;
			r.then(function(v) { a.wait = false; if (v === false) giveUp(a); else if (ap === a && ((!state.dirty && !state.busy) || !alive())) { finish(); render(); place(); } },
				function() { a.wait = false; giveUp(a); });
		}
		setTimeout(function() { if (ap === a && !a.wait && !a.sawBusy && !state.busy && state.dirty) giveUp(a); }, 2500);
	}
	el.set = function(dirty, busy, text, label) {
		state.dirty = !!dirty; state.busy = !!busy; state.text = text || ''; state.label = label || '';
		if (ap) {
			if (state.busy) ap.sawBusy = true;
			else if (!state.dirty) finish();
			else if (ap.sawBusy && !ap.wait) ap = null;
		}
		render(); place();
		return el;
	};
	el.isDirty = function() { return state.dirty; };
	el._zmRender = render;
	render();
	return el;
}

function editorBar(ta, o) {
	var orig = ta.value, busy = false;
	var bar = saveBar({ saveLabel: o.saveLabel, text: o.text, onCancel: function() {
		if (o.onCancel) { o.onCancel(); return; }
		ta.value = orig;
		sync();
	}, onSave: function() {
		busy = true; sync();
		Promise.resolve(o.onSave(ta.value)).then(function(ok) {
			busy = false;
			if (ok !== false) orig = ta.value;
			sync();
		}, function() { busy = false; sync(); });
	} });
	function sync() { bar.set(ta.value !== orig, busy); }
	ta.addEventListener('input', sync);
	bar.reset = function(v) { if (v != null) ta.value = v; orig = ta.value; busy = false; sync(); };
	bar.dirty = function() { return ta.value !== orig; };
	return bar;
}

		function row(label, node) {
			return E('div', { 'class': 'zm-row' }, [ E('span', { 'class': 'zm-label' }, label), node ]);
		}

function upstream_badge(cls, text) {
	return E('span', { 'class': 'zm-badge ' + cls }, [ E('span', { 'class': 'zm-dot' }), text ]);
}

function upstream_card(title, kids) {
	return E('div', { 'class': 'zm-card' }, [ title ? E('h3', {}, title) : E([]) ].concat(kids || []));
}
function upstream_btn(text, cls, fn, off) {
	return E('button', { 'class': 'cbi-button ' + (cls || 'cbi-button-action'), 'disabled': off ? '' : null, 'click': fn }, text);
}
