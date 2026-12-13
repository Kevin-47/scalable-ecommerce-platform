-- Local development seed data for Scalable E-commerce Platform
-- Author: kevingeorge

INSERT INTO categories (id, name, description)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'Electronics', 'Consumer electronics and accessories'),
    ('22222222-2222-2222-2222-222222222222', 'Apparel', 'Everyday clothing and essentials')
ON CONFLICT (name) DO NOTHING;

INSERT INTO products (id, category_id, name, description, price, stock_quantity, sku)
VALUES
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', '11111111-1111-1111-1111-111111111111', 'Wireless Mechanical Keyboard', 'Compact 75% hot-swappable mechanical keyboard', 12900, 50, 'ELEC-KB-001'),
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', '11111111-1111-1111-1111-111111111111', 'USB-C Multiport Hub', '7-in-1 aluminum USB-C hub with 100W PD', 4900, 120, 'ELEC-HUB-002'),
    ('cccccccc-cccc-cccc-cccc-cccccccccccc', '22222222-2222-2222-2222-222222222222', 'Heavyweight Cotton Hoodie', 'Organic heavyweight fleece hoodie', 6800, 80, 'APP-HD-003')
ON CONFLICT (sku) DO NOTHING;
