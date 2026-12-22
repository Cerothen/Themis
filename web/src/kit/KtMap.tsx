import { Box } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';
import { useEffect, useRef } from 'react';
import { api, unwrap } from '../api/client';

export interface MapDot {
  lat: number;
  lon: number;
  label?: string;
}

export interface KtMapProps {
  dots?: MapDot[];
  /** Joins the dots in order. */
  path?: boolean;
  circle?: { lat: number; lon: number; radiusM: number };
  onPick?: (lat: number, lon: number) => void;
  height?: number;
}

/** A Leaflet map with tiles from the address the server is configured with. */
export function KtMap({ dots = [], path, circle, onPick, height = 320 }: KtMapProps) {
  const cfg = useQuery({ queryKey: ['maps'], queryFn: () => unwrap(api.GET('/api/v1/maps')), staleTime: Infinity });
  const el = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const layer = useRef<L.LayerGroup | null>(null);
  const pick = useRef(onPick);
  pick.current = onPick;
  const fitted = useRef('');

  useEffect(() => {
    if (!el.current || !cfg.data) return;
    const m = L.map(el.current).setView([0, 0], 1);
    L.tileLayer(cfg.data.tileUrl, { maxZoom: 19, attribution: '&copy; OpenStreetMap' }).addTo(m);
    m.on('click', (e) => pick.current?.(Math.round(e.latlng.lat * 1e6) / 1e6, Math.round(e.latlng.wrap().lng * 1e6) / 1e6));
    map.current = m;
    layer.current = L.layerGroup().addTo(m);
    fitted.current = '';
    return () => { m.remove(); map.current = null; };
  }, [cfg.data]);

  useEffect(() => {
    const m = map.current;
    const g = layer.current;
    if (!m || !g) return;
    g.clearLayers();
    const points = dots.map((d) => L.latLng(d.lat, d.lon));
    if (path && points.length > 1) L.polyline(points, { weight: 2 }).addTo(g);
    for (const d of dots) {
      const c = L.circleMarker([d.lat, d.lon], { radius: 5, fillOpacity: 0.9 }).addTo(g);
      if (d.label) c.bindTooltip(document.createTextNode(d.label) as unknown as HTMLElement);
    }
    if (circle) L.circle([circle.lat, circle.lon], { radius: circle.radiusM }).addTo(g);
    // Move the view only when what is shown changes place, not while a radius is edited.
    const key = JSON.stringify([points, circle && [circle.lat, circle.lon]]);
    if (key === fitted.current) return;
    fitted.current = key;
    if (circle && (circle.lat || circle.lon)) m.setView([circle.lat, circle.lon], Math.max(m.getZoom(), 15));
    else if (points.length) m.fitBounds(L.latLngBounds(points).pad(0.2), { maxZoom: 16 });
  });

  return <Box ref={el} h={height} style={{ borderRadius: 8, zIndex: 0 }} />;
}
