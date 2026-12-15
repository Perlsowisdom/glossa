// Get Bibles: the order of the catalogue sources and the duplicates hidden from the less preferred
// ones, in plain words. Pure functions, so they can be tested.

// moveSource returns the order with the source at index moved by delta places (-1 up, 1 down); a
// move off either end changes nothing.
export function moveSource(order: string[], index: number, delta: number): string[] {
  const to = index + delta;
  if (index < 0 || index >= order.length || to < 0 || to >= order.length) return order.slice();
  const out = order.slice();
  [out[index], out[to]] = [out[to], out[index]];
  return out;
}

export const sourceMoveLabel = (name: string, delta: number): string => `Move ${name} ${delta < 0 ? "up" : "down"}`;

export function hiddenText(n: number): string {
  return `${n} ${n === 1 ? "duplicate" : "duplicates"} hidden from less preferred sources`;
}

export const showDuplicatesLabel = (showing: boolean): string => (showing ? "Hide them" : "Show them");

export const alsoInText = (name: string): string => `Also in ${name}`;
