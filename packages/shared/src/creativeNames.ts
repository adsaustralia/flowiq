import type { OrderFormValues } from './types';

export const CREATIVE_NAMES_REQUIRED = 'Assign a creative name to every artwork before submitting to PrintIQ or downloading visuals or installs.';

export function creativeNameValidationError(values: Pick<OrderFormValues, 'printImages' | 'creativeNameAssignments'>): string {
  const images = new Set(values.printImages.map((image) => image.id));
  const assignedImages = new Set<string>();
  const assignedNumbers = new Set<number>();
  for (const [name, imageId] of Object.entries(values.creativeNameAssignments ?? {})) {
    // Deleted artworks must not reserve names.
    if (!images.has(imageId)) continue;
    const match = /^Creative([1-9]\d*)$/.exec(name);
    if (!match || !Number.isSafeInteger(Number(match[1])) || assignedImages.has(imageId) || assignedNumbers.has(Number(match[1]))) {
      return 'Each artwork must have one unique creative name. Clear duplicate or invalid assignments first.';
    }
    assignedImages.add(imageId);
    assignedNumbers.add(Number(match[1]));
  }
  return images.size > 0 && assignedImages.size === images.size ? '' : CREATIVE_NAMES_REQUIRED;
}

export function assignCreativeName(assignments: Record<string, string>, imageIds: string[], imageId: string, name: string): { assignments: Record<string, string>; error: string } {
  const images = new Set(imageIds);
  if (!images.has(imageId)) return { assignments, error: 'This artwork is no longer available.' };
  const active = Object.fromEntries(Object.entries(assignments).filter(([, id]) => images.has(id)));
  if (name && (!/^Creative([1-9]\d*)$/.test(name) || !Number.isSafeInteger(Number(name.slice(8))))) return { assignments, error: 'Select a valid creative name.' };
  if (name && active[name] && active[name] !== imageId) {
    return { assignments, error: `${name} is already chosen. Clear it from the other artwork first.` };
  }
  const next = Object.fromEntries(Object.entries(active).filter(([, id]) => id !== imageId));
  if (name) next[name] = imageId;
  return { assignments: next, error: '' };
}

/** Fill only the requested artwork IDs, in order, using the first available number. */
export function fillCreativeNames(
  assignments: Record<string, string>,
  imageIds: string[],
  targetIds: string[],
): Record<string, string> {
  const activeIds = new Set(imageIds);
  const next = Object.fromEntries(Object.entries(assignments).filter(([, id]) => activeIds.has(id)));
  const namedIds = new Set(Object.values(next));
  let number = 1;
  for (const id of targetIds) {
    if (!activeIds.has(id) || namedIds.has(id)) continue;
    while (Object.hasOwn(next, `Creative${number}`)) number++;
    next[`Creative${number++}`] = id;
    namedIds.add(id);
  }
  return next;
}
export function reorderCreativeName(
  assignments: Record<string, string>,
  imageIds: string[],
  imageId: string,
  destination: string,
  mode: 'swap' | 'move',
): { assignments: Record<string, string>; error: string } {
  const activeIds = new Set(imageIds);
  const names = Object.keys(assignments)
    .filter((name) => /^Creative[1-9]\d*$/.test(name) &&
      Number.isSafeInteger(Number(name.slice(8))) && activeIds.has(assignments[name]))
    .sort((a, b) => Number(a.slice(8)) - Number(b.slice(8)));
  const source = names.findIndex((name) => assignments[name] === imageId);
  const target = names.indexOf(destination);
  if (source < 0 || target < 0 || source === target) {
    return { assignments, error: 'These creative names have changed. Choose the destination again.' };
  }

  const next = { ...assignments };
  if (mode === 'swap') {
    next[names[source]] = assignments[destination];
    next[destination] = imageId;
  } else {
    const first = Math.min(source, target);
    const slots = names.slice(first, Math.max(source, target) + 1);
    const orderedIds = slots.map((name) => assignments[name]);
    orderedIds.splice(source - first, 1);
    orderedIds.splice(target - first, 0, imageId);
    slots.forEach((name, index) => { next[name] = orderedIds[index]; });
  }
  return { assignments: next, error: '' };
}
