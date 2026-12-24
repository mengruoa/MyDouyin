package app

// autoLoadMargin is how near, in DIPs, the end of a paged list must come
// before its next page loads. The generic autoload helper arrived later than
// the Hongguo grid fix; this fork keeps the same distance for that grid.
const autoLoadMargin = 160
