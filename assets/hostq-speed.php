<?php
/*
Plugin Name: hostQ speed
Description: What you turned on in hostQ under WordPress, Speed. hostQ removes this file when everything there is off.
Version: 1
License: AGPL-3.0-or-later
*/

if (!defined('ABSPATH')) {
	return;
}

$hostq_speed = explode(' ', '{{ON}}');

// Every browser of today can show emoji by itself.
if (in_array('emoji', $hostq_speed, true)) {
	add_action('init', function () {
		foreach (array('wp_head', 'admin_print_scripts', 'embed_head') as $hook) {
			remove_action($hook, 'print_emoji_detection_script', 'wp_head' === $hook ? 7 : 10);
		}
		foreach (array('wp_enqueue_scripts', 'admin_enqueue_scripts', 'enqueue_embed_scripts') as $hook) {
			remove_action($hook, 'wp_enqueue_emoji_styles');
		}
		remove_action('wp_print_styles', 'print_emoji_styles');
		remove_action('admin_print_styles', 'print_emoji_styles');
	}, 1);
	add_filter('emoji_svg_url', '__return_false');
}

// Less than the 150 seconds after which WordPress thinks that an editor has left a page.
if (in_array('heartbeat', $hostq_speed, true)) {
	add_filter('heartbeat_settings', function ($settings) {
		$settings['interval'] = 120;
		$settings['minimalInterval'] = 120;
		return $settings;
	}, 99);
}

if (in_array('versions', $hostq_speed, true)) {
	add_filter('wp_revisions_to_keep', function ($keep) {
		return $keep < 0 || $keep > 10 ? 10 : $keep;
	}, 99);
}

unset($hostq_speed);
