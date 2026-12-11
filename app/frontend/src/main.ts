import { mount } from 'svelte';
import App from './App.svelte';
import './tokens.css';
import './vpro.css';
import './styles/workbenches.css';

declare const __VPRO_WEB_READONLY__: boolean | undefined;

if (typeof __VPRO_WEB_READONLY__ !== 'undefined' && __VPRO_WEB_READONLY__ === true) {
  void import('./web/webMeta').then((m) => m.mountWeb(mount as never));
} else {
  mount(App, { target: document.getElementById('app')! });
}
