export interface ICoordinates {
  lat: number;
  lon: number;
}

/** Первые два числа из свободного текста: «55.75, 37.62», «55,75 37,62», «55.75;37.62». */
export function parseCoordinates(value?: string | null): ICoordinates | null {
  if (!value) {
    return null;
  }

  const parts = value.match(/-?\d+(?:[.,]\d+)?/g) || [];

  if (parts.length < 2) {
    return null;
  }

  const lat = Number(parts[0]!.replace(',', '.'));
  const lon = Number(parts[1]!.replace(',', '.'));

  if (Number.isNaN(lat) || Number.isNaN(lon)) {
    return null;
  }

  return { lat, lon };
}

/** То же, но значения вне диапазона широты (±90) и долготы (±180) отбрасываются. */
export function parseValidCoordinates(value?: string | null): ICoordinates | null {
  const coords = parseCoordinates(value);
  if (!coords) return null;
  if (Math.abs(coords.lat) > 90 || Math.abs(coords.lon) > 180) return null;
  return coords;
}
