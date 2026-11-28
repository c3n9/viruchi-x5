CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public;

ALTER TABLE orders ADD COLUMN delivery_area public.geography(Point,4326);

UPDATE orders SET delivery_area = public.ST_SetSRID(public.ST_MakePoint(37.385, 55.417), 4326)::public.geography;
ALTER TABLE orders ALTER COLUMN delivery_area SET NOT NULL;
CREATE INDEX orders_delivery_area_idx ON orders USING gist (delivery_area);
