import type {MarketPoint} from '../api';

/** X is elapsed time, including gaps between publication dates. */
export function marketCoordinates(points: MarketPoint[], width: number, height: number, inset: number) {
    const values = points.map(point => point.value);
    const low = Math.min(...values);
    const high = Math.max(...values);
    const start = Date.parse(points[0].date);
    const duration = Date.parse(points[points.length - 1].date) - start || 1;
    return points.map(point => [
        inset + (Date.parse(point.date) - start) / duration * (width - 2 * inset),
        high === low ? height / 2 : inset + (high - point.value) / (high - low) * (height - 2 * inset),
    ]);
}
