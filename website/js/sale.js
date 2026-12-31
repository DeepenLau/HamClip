// Marks the page while the sale runs. The HTML carries both wordings: .reg is the
// list price, .sale shows instead under html.on-sale.

import { SITE_CONFIG } from './config.js';

const { sale, creemCheckoutUrl } = SITE_CONFIG;
const now = Date.now();

export const onSale = Boolean(creemCheckoutUrl) && now >= sale.startsAt && now < sale.endsAt;
export const checkoutUrl = onSale ? `${creemCheckoutUrl}?discount_code=${sale.code}` : creemCheckoutUrl;

document.documentElement.classList.toggle('on-sale', onSale);
