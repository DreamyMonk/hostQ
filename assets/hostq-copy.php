<?php
/*
Plugin Name: hostQ test copy
Description: Keeps this copy quiet: no emails, no planned tasks, no online payments, no search engines. hostQ never puts this file into the live website.
Version: 1
License: AGPL-3.0-or-later
*/

if (!defined('ABSPATH')) {
	return;
}

// Planned tasks would send reminders and renew subscriptions a second time.
if (defined('DOING_CRON') && DOING_CRON && !(defined('WP_CLI') && WP_CLI)) {
	exit;
}
if (!defined('DISABLE_WP_CRON')) {
	define('DISABLE_WP_CRON', true);
}
add_filter('action_scheduler_allow_async_request_runner', '__return_false', PHP_INT_MAX);
add_filter('action_scheduler_queue_runner_concurrent_batches', '__return_zero', PHP_INT_MAX);

// The password of the copy is for Nginx. WordPress would take it for one of its own.
foreach (array('PHP_AUTH_USER', 'PHP_AUTH_PW', 'HTTP_AUTHORIZATION', 'REDIRECT_HTTP_AUTHORIZATION', 'REMOTE_USER') as $hostq_key) {
	unset($_SERVER[$hostq_key]);
}
unset($hostq_key);

// The second filter is for plugins that bring a wp_mail of their own.
add_filter('pre_wp_mail', '__return_true', PHP_INT_MAX);
add_filter('wp_mail', function ($mail) {
	if (is_array($mail)) {
		$mail['to'] = array();
	}
	return $mail;
}, PHP_INT_MAX);

add_filter('pre_option_blog_public', function () {
	return '0';
}, PHP_INT_MAX);
add_filter('jetpack_offline_mode', '__return_true', PHP_INT_MAX);
add_filter('jetpack_is_staging_site', '__return_true', PHP_INT_MAX);

// The copy has the keys of the live shop, so a payment here would be a real one.
add_filter('woocommerce_available_payment_gateways', function ($gateways) {
	return is_array($gateways) ? array_intersect_key($gateways, array('bacs' => 1, 'cheque' => 1, 'cod' => 1)) : $gateways;
}, PHP_INT_MAX);

// The certificate can come later than the copy.
if (is_ssl()) {
	$hostq_https = function ($address) {
		return is_string($address) ? preg_replace('#^http://#i', 'https://', $address) : $address;
	};
	add_filter('option_home', $hostq_https, PHP_INT_MAX);
	add_filter('option_siteurl', $hostq_https, PHP_INT_MAX);
	add_action('send_headers', function () {
		header('Content-Security-Policy: upgrade-insecure-requests', false);
	});
	unset($hostq_https);
}

add_action('admin_bar_menu', function ($bar) {
	$bar->add_node(array('id' => 'hostq-copy', 'title' => 'Test copy', 'meta' => array('title' => 'This is not the live website. It sends no emails and takes no online payments.')));
}, 1);
