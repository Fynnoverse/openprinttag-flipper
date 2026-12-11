import { defineModule } from '@prusa/connect-ui/slots';

import { holdHost } from './host';
import Page from './page.svelte';
import './styles.css';

export default defineModule((host) => {
  holdHost(host);
  host.register.page('openprinttag', Page);
});
