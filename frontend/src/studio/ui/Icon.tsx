// Icon renders one Material Symbols Outlined glyph by ligature name;
// the subsetted font (wght 200, GRAD 0, FILL 0, opsz 24) is bundled, so
// no runtime CDN request happens.
export function Icon({ name, className }: { name: string; className?: string }) {
  return <span className={`material-symbol ${className ?? ""}`}>{name}</span>;
}
