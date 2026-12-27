// Central commercial & support configuration shared by the Chinese and English sites.
// Keep supportEmail identical to Creem Dashboard -> Settings -> Business Details.

export const SITE_CONFIG = {
  supportEmail: 'support@deepen.dev',
  priceDisplay: '$9.9',
  trialDays: 7,
  deviceLimit: 3,
  refundDays: 14,

  // Paste your Creem Checkout URL here once created (e.g. 'https://www.creem.io/payment/prod_xxx').
  // When non-empty, pricing CTA buttons marked [data-creem-buy] open Creem Checkout directly.
  creemCheckoutUrl: '',

  // Replace with your direct signed macOS .dmg asset URL once uploaded to Releases.
  macDownloadUrl: 'https://github.com/DeepenLau/HamClip/releases',
  testflightUrl: 'https://testflight.apple.com/join/SgCCxzg9',
};
