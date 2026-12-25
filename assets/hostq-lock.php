<?php
/*
Plugin Name: hostQ Lock code
Description: The code of this website is locked in hostQ, so nothing can be installed or changed from here. hostQ removes this file when you unlock it.
Version: 1
License: AGPL-3.0-or-later
*/

// The lock itself is in the file rights of the server, not here. This only keeps
// WordPress from offering what would fail. Updates run from hostQ.
if (!defined('ABSPATH') || PHP_SAPI === 'cli') {
	return;
}

add_filter('file_mod_allowed', '__return_false');
add_action('admin_notices', function () {
	$screen = function_exists('get_current_screen') ? get_current_screen() : null;
	if ($screen && in_array($screen->id, array('plugins', 'themes', 'update-core', 'dashboard'), true) && current_user_can('manage_options')) {
		echo '<div class="notice notice-info"><p>The code of this website is locked in hostQ. Automatic updates go on. To install, update or remove plugins and themes, use WordPress in hostQ, or unlock the code there under Web server.</p></div>';
	}
});
