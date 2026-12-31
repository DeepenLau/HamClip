// Central commercial & support configuration shared by the Chinese and English sites.
// Keep supportEmail identical to Creem Dashboard -> Settings -> Business Details.

export const SITE_CONFIG = {
  supportEmail: 'support@deepen.dev',
  priceDisplay: '$9.9',
  trialDays: 7,
  deviceLimit: 3,
  refundDays: 14,

  // Live Creem checkout. Pricing buttons marked [data-creem-buy] open it directly;
  // set to '' to stop selling and restore the links written in the HTML.
  creemCheckoutUrl: 'https://www.creem.io/product/prod_17hXuFba0OepHF5O3aNpEM',

  // Replace with your direct signed macOS .dmg asset URL once uploaded to Releases.
  macDownloadUrl: 'https://github.com/DeepenLau/HamClip/releases',
  testflightUrl: 'https://testflight.apple.com/join/SgCCxzg9',
  // Limited-time sale. The pages switch to it and back by themselves, so no
  // deploy is needed at either end. The discount code lives in Creem, whose
  // expiry must not be earlier than endsAt, or checkout asks the full price.
  sale: {
    code: 'NEWYEAR2027',
    startsAt: Date.UTC(2026, 11, 31, 16), // 1 Jan 00:00 in UTC+8
    endsAt: Date.UTC(2027, 0, 8),
  },
};
