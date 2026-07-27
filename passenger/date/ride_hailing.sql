CREATE DATABASE IF NOT EXISTS ride_hailing DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE ride_hailing;

CREATE TABLE IF NOT EXISTS passengers (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客业务ID',
  phone VARCHAR(32) NOT NULL DEFAULT '' COMMENT '手机号',
  phone_verified TINYINT(1) NOT NULL DEFAULT 0 COMMENT '手机号是否验证',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '账号状态:1正常 2禁用',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_passenger_id (passenger_id),
  KEY idx_phone (phone)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='乘客账号表';

CREATE TABLE IF NOT EXISTS passenger_real_names (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客业务ID',
  real_name VARCHAR(64) NOT NULL DEFAULT '' COMMENT '真实姓名',
  id_card_no_cipher TEXT NOT NULL COMMENT '身份证号密文',
  id_card_no_mask VARCHAR(32) NOT NULL DEFAULT '' COMMENT '身份证号脱敏展示',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '认证状态:1未认证 2待审核 3已认证 4已驳回',
  reject_reason VARCHAR(255) NOT NULL DEFAULT '' COMMENT '驳回原因',
  verified_at DATETIME NULL COMMENT '认证通过时间',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_passenger_id (passenger_id),
  KEY idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='乘客实名认证表';

CREATE TABLE IF NOT EXISTS carpool_orders (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客ID',
  driver_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '司机ID快照',
  trip_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '司机行程ID',
  start_address VARCHAR(255) NOT NULL COMMENT '出发地',
  start_city VARCHAR(64) NOT NULL DEFAULT '' COMMENT '出发城市',
  start_lng DECIMAL(10,6) NOT NULL COMMENT '出发经度',
  start_lat DECIMAL(10,6) NOT NULL COMMENT '出发纬度',
  end_address VARCHAR(255) NOT NULL COMMENT '目的地',
  end_city VARCHAR(64) NOT NULL DEFAULT '' COMMENT '目的城市',
  end_lng DECIMAL(10,6) NOT NULL COMMENT '目的经度',
  end_lat DECIMAL(10,6) NOT NULL COMMENT '目的纬度',
  departure_mode TINYINT NOT NULL COMMENT '出行模式:1即时 2预约',
  departure_time DATETIME NOT NULL COMMENT '出行时间',
  special_requirements JSON NULL COMMENT '特殊需求',
  passenger_count INT NOT NULL DEFAULT 1 COMMENT '乘车人数',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '订单状态:1待支付 2已支付 3待接单 4已接单 5行程中 6已完成 7已取消 8已关闭',
  pay_deadline DATETIME NOT NULL COMMENT '支付截止时间',
  paid_at DATETIME NULL COMMENT '支付时间',
  completed_at DATETIME NULL COMMENT '完成时间',
  route_polyline MEDIUMTEXT NULL COMMENT '路线轨迹',
  distance_meters INT NOT NULL DEFAULT 0 COMMENT '路线距离米',
  duration_seconds INT NOT NULL DEFAULT 0 COMMENT '路线耗时秒',
  insurance_confirmed TINYINT(1) NOT NULL DEFAULT 0 COMMENT '是否确认保险告知',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_order_id (order_id),
  KEY idx_passenger_status (passenger_id,status),
  KEY idx_pay_deadline (pay_deadline)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车订单表';

CREATE TABLE IF NOT EXISTS carpool_order_prices (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  distance_meters INT NOT NULL DEFAULT 0 COMMENT '计费距离米',
  distance_km DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '计费距离公里',
  base_price DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '起步价快照',
  price_per_km DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '每公里单价快照',
  original_amount DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '原价',
  discount_amount DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '折扣金额',
  payable_amount DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '应付金额',
  rule_version VARCHAR(32) NOT NULL DEFAULT '' COMMENT '计费规则版本',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_order_id (order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车订单价格快照表';

CREATE TABLE IF NOT EXISTS carpool_payments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  payment_id VARCHAR(64) NOT NULL COMMENT '支付流水ID',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客ID',
  channel VARCHAR(32) NOT NULL DEFAULT '' COMMENT '支付渠道',
  amount DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '支付金额',
  payment_token TEXT NULL COMMENT '支付凭证',
  payment_signature TEXT NULL COMMENT '支付签名',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '支付状态:1待支付 2成功 3失败 4关闭',
  paid_at DATETIME NULL COMMENT '支付成功时间',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_payment_id (payment_id),
  KEY idx_order_id (order_id),
  KEY idx_passenger_id (passenger_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车支付流水表';

CREATE TABLE IF NOT EXISTS carpool_shares (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  share_token VARCHAR(128) NOT NULL COMMENT '分享token',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  expired_at DATETIME NOT NULL COMMENT '过期时间',
  revoked TINYINT(1) NOT NULL DEFAULT 0 COMMENT '是否撤销',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_share_token (share_token),
  KEY idx_order_id (order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车行程分享表';

CREATE TABLE IF NOT EXISTS carpool_sos_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  sos_id VARCHAR(64) NOT NULL COMMENT '求助事件ID',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客ID',
  current_address VARCHAR(255) NOT NULL DEFAULT '' COMMENT '当前位置',
  current_city VARCHAR(64) NOT NULL DEFAULT '' COMMENT '当前城市',
  current_lng DECIMAL(10,6) NOT NULL DEFAULT 0 COMMENT '当前经度',
  current_lat DECIMAL(10,6) NOT NULL DEFAULT 0 COMMENT '当前纬度',
  message VARCHAR(500) NOT NULL DEFAULT '' COMMENT '求助备注',
  status VARCHAR(32) NOT NULL DEFAULT 'created' COMMENT '处理状态',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_sos_id (sos_id),
  KEY idx_order_id (order_id),
  KEY idx_passenger_id (passenger_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车紧急求助表';

CREATE TABLE IF NOT EXISTS carpool_reviews (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  review_id VARCHAR(64) NOT NULL COMMENT '评价ID',
  order_id VARCHAR(64) NOT NULL COMMENT '订单ID',
  passenger_id VARCHAR(64) NOT NULL COMMENT '乘客ID',
  rating TINYINT NOT NULL COMMENT '评分1-5',
  content VARCHAR(500) NOT NULL DEFAULT '' COMMENT '评价内容',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_review_id (review_id),
  UNIQUE KEY uk_order_id (order_id),
  KEY idx_passenger_id (passenger_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='顺风车乘客评价司机表';

CREATE TABLE IF NOT EXISTS shuttle_routes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  route_id VARCHAR(64) NOT NULL COMMENT '线路ID',
  route_no VARCHAR(20) NOT NULL COMMENT '线路编号',
  route_name VARCHAR(64) NOT NULL COMMENT '线路名称',
  start_station_id VARCHAR(64) NOT NULL COMMENT '起点站ID',
  end_station_id VARCHAR(64) NOT NULL COMMENT '终点站ID',
  total_duration_minutes INT NOT NULL DEFAULT 0 COMMENT '全程耗时分钟',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '状态:1草稿 2运营中 3禁用',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_route_id (route_id),
  UNIQUE KEY uk_route_no (route_no),
  KEY idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车线路表';

CREATE TABLE IF NOT EXISTS shuttle_route_tags (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  route_id VARCHAR(64) NOT NULL COMMENT '线路ID',
  tag_name VARCHAR(32) NOT NULL COMMENT '标签名称',
  visible TINYINT(1) NOT NULL DEFAULT 1 COMMENT '乘客端是否可见',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_route_id (route_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车线路标签表';

CREATE TABLE IF NOT EXISTS shuttle_stations (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  station_id VARCHAR(64) NOT NULL COMMENT '站点ID',
  station_name VARCHAR(64) NOT NULL COMMENT '站点名称',
  station_no VARCHAR(32) NOT NULL DEFAULT '' COMMENT '站点编号',
  address VARCHAR(255) NOT NULL DEFAULT '' COMMENT '站点地址',
  longitude DECIMAL(10,6) NOT NULL COMMENT '经度',
  latitude DECIMAL(10,6) NOT NULL COMMENT '纬度',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_station_id (station_id),
  KEY idx_station_name (station_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车站点表';

CREATE TABLE IF NOT EXISTS shuttle_route_stations (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  route_id VARCHAR(64) NOT NULL COMMENT '线路ID',
  station_id VARCHAR(64) NOT NULL COMMENT '站点ID',
  station_type TINYINT NOT NULL COMMENT '站点类型:1上车点 2下车点 3途经点',
  duration_from_start_minutes INT NOT NULL DEFAULT 0 COMMENT '从始发站到该站耗时分钟',
  sort_no INT NOT NULL DEFAULT 0 COMMENT '排序号',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_route_station (route_id, station_id),
  KEY idx_route_duration (route_id, duration_from_start_minutes)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车线路站点关系表';

CREATE TABLE IF NOT EXISTS shuttle_trips (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  trip_id VARCHAR(64) NOT NULL COMMENT '班次ID',
  route_id VARCHAR(64) NOT NULL COMMENT '线路ID',
  departure_date DATE NOT NULL COMMENT '发车日期',
  departure_time TIME NOT NULL COMMENT '发车时间',
  status TINYINT NOT NULL DEFAULT 1 COMMENT '状态:1可售 2售罄 3已发车 4已取消',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_trip_id (trip_id),
  KEY idx_route_date (route_id, departure_date),
  KEY idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车班次表';

CREATE TABLE IF NOT EXISTS shuttle_trip_station_arrivals (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  trip_id VARCHAR(64) NOT NULL COMMENT '班次ID',
  station_id VARCHAR(64) NOT NULL COMMENT '站点ID',
  estimated_arrival_time TIME NOT NULL COMMENT '预计到达时间',
  duration_from_start_minutes INT NOT NULL DEFAULT 0 COMMENT '从始发站到该站耗时分钟',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_trip_station (trip_id, station_id),
  KEY idx_trip_id (trip_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='班车班次站点到达时间表';

CREATE TABLE IF NOT EXISTS system_configs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  config_key VARCHAR(128) NOT NULL COMMENT '配置键',
  config_value JSON NOT NULL COMMENT '配置值',
  description VARCHAR(255) NOT NULL DEFAULT '' COMMENT '说明',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_config_key (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='系统配置表';
