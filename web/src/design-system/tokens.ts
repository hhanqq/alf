/** Project tokens. `reference` values are measured from the video, not published bank specifications. */
export const tokens = {
  font: { family: 'Alfa Interface Sans', weights: [400,500,700], size: { caption:12, label:14, body:16, lead:20, section:24, page:32, display:40 } },
  space: { xxs:4, xs:8, sm:12, md:16, lg:24, xl:32, xxl:48 },
  radius: { control:16, action:20, card:24, panel:24, pill:999 },
  color: { canvas:'#f2f6f7',surface:'#ffffff',text:'#27292c',muted:'#646b73',border:'#e2e7eb',brand:'#ef3124',focus:'#255fba',risk:'#943f2b',riskBg:'#fff0e9',opportunity:'#206342',opportunityBg:'#eaf6ee',watch:'#315d91',watchBg:'#edf3fb',bank:'#66529a',bankBg:'#f3f0fc' },
  layout: { sidebar:208, contentMax:1480, feed:288, gap:24, breakpoint:{compact:760,feedStack:1180} },
  motion:{fast:120,standard:200,ease:'cubic-bezier(.16,1,.3,1)'},
} as const;
