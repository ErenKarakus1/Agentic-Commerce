BEGIN;

INSERT INTO shops (name, description)
SELECT seed.name, seed.description
FROM (VALUES
    ('Good Measure Kitchen', 'Thoughtful cookware for everyday kitchens.'),
    ('Fold & Field Goods', 'Practical carry goods and durable everyday essentials.'),
    ('Northside Roasters', 'Freshly roasted coffee beans and practical home brewing gear.'),
    ('Juniper Light Studio', 'Handmade ceramic lighting and small batch desk lamps.')
) AS seed(name, description)
WHERE NOT EXISTS (
    SELECT 1 FROM shops existing WHERE existing.name = seed.name
);

INSERT INTO products (shop_id, name, description, price_cents, currency, stock)
SELECT shop.id, seed.name, seed.description, seed.price_cents, 'USD', 10
FROM (VALUES
    ('Good Measure Kitchen', '10-Inch Cast Iron Skillet', 'A seasoned cast iron pan for everyday stovetop cooking.', 3200),
    ('Fold & Field Goods', '12-Inch Carbon Steel Frying Pan', 'A responsive carbon steel pan that works well for searing and everyday cooking.', 4200),
    ('Good Measure Kitchen', 'Stainless Steel Everyday Frying Pan', 'A durable stainless steel pan for everyday cooking.', 3800),
    ('Northside Roasters', 'Northside House Coffee Beans', 'Fresh medium roast whole coffee beans from Northside Roasters.', 1600),
    ('Northside Roasters', 'Northside Compact Coffee Grinder', 'A compact burr coffee grinder for freshly ground beans.', 4800),
    ('Juniper Light Studio', 'Handmade Ceramic Table Lamp', 'A handmade ceramic lamp with a warm linen shade, crafted in a small studio.', 7200),
    ('Juniper Light Studio', 'Juniper Brass Desk Lamp', 'An adjustable brass desk lamp with a warm focused light.', 2400),
    ('Juniper Light Studio', 'Moss Green Ceramic Desk Lamp', 'A handmade ceramic desk lamp with a soft green glaze.', 2800)
) AS seed(shop_name, name, description, price_cents)
JOIN shops shop ON shop.name = seed.shop_name
WHERE NOT EXISTS (
    SELECT 1
    FROM products existing
    WHERE existing.shop_id = shop.id AND existing.name = seed.name
);

COMMIT;
