<?php
/*
Plugin Name: hostQ page cache
Description: Tells hostQ which pages changed, so that all others can stay stored for hours. Turn it off in hostQ under Caching.
Version: 1
License: AGPL-3.0-or-later
*/

// hostQ writes this file and replaces it with its updates. When it is missing or
// hostQ does not answer, pages are only kept for the short time set in hostQ.
// To switch it off by hand: define('HOSTQ_CACHE', false) in wp-config.php.

if (!defined('ABSPATH') || (defined('HOSTQ_CACHE') && !HOSTQ_CACHE) || is_multisite()) {
	return;
}

final class HostQ_Page_Cache {
	const DIR = '{{DIR}}';   // only this website and hostQ can open it
	const KEEP = 21600;      // six hours: security codes in pages work for at least twelve

	private static $all = false;
	private static $button = false;
	private static $posts = array();
	private static $paths = array();

	public static function start() {
		header_register_callback(array(__CLASS__, 'headers'));
		add_action('shutdown', array(__CLASS__, 'tell'), 1000);

		// Pages, posts and products.
		add_action('pre_post_update', array(__CLASS__, 'before'));
		add_action('before_delete_post', array(__CLASS__, 'gone'));
		add_action('transition_post_status', array(__CLASS__, 'status'), 10, 3);
		add_action('post_updated', array(__CLASS__, 'updated'), 10, 3);
		add_action('set_object_terms', array(__CLASS__, 'terms'), 10, 6);
		foreach (array('added_post_meta', 'updated_post_meta', 'deleted_post_meta') as $hook) {
			add_action($hook, array(__CLASS__, 'meta'), 10, 3);
		}
		foreach (array('woocommerce_update_product', 'woocommerce_update_product_variation', 'woocommerce_product_set_stock_status', 'woocommerce_variation_set_stock_status') as $hook) {
			add_action($hook, array(__CLASS__, 'product'));
		}
		foreach (array('woocommerce_product_set_stock', 'woocommerce_variation_set_stock') as $hook) {
			add_action($hook, array(__CLASS__, 'product'));
		}

		// Comments.
		add_action('wp_insert_comment', array(__CLASS__, 'comment'));
		add_action('edit_comment', array(__CLASS__, 'comment'));
		add_action('delete_comment', array(__CLASS__, 'comment'));
		add_action('transition_comment_status', array(__CLASS__, 'commentStatus'), 10, 3);

		// What can be on every page.
		foreach (array('switch_theme', 'customize_save_after', 'wp_update_nav_menu', 'wp_delete_nav_menu', 'update_option_sidebars_widgets',
			'activated_plugin', 'deactivated_plugin', 'upgrader_process_complete', 'deleted_user', 'edited_term', 'delete_term',
			'permalink_structure_changed', '_core_updated_successfully', 'import_end') as $hook) {
			add_action($hook, array(__CLASS__, 'everything'), 10, 0);
		}
		add_action('profile_update', array(__CLASS__, 'author'));
		foreach (array('added_option', 'updated_option', 'deleted_option') as $hook) {
			add_action($hook, array(__CLASS__, 'option'));
		}
		add_action('init', array(__CLASS__, 'themeFiles'));

		add_action('admin_bar_menu', array(__CLASS__, 'bar'), 90);
		add_action('admin_post_hostq_clear', array(__CLASS__, 'clear'));
		add_action('admin_notices', array(__CLASS__, 'notice'));
	}

	// hostQ renews the date of this file while it listens.
	private static function listens() {
		return @filemtime(dirname(self::DIR) . '/ready') > time() - 180 && @is_writable(self::DIR);
	}

	// ---- How long a page is kept ----

	// Runs when PHP is about to send the headers, so nothing can change after it.
	// Only a plain page for nobody in particular is kept for hours.
	public static function headers() {
		if (($_SERVER['REQUEST_METHOD'] ?? '') !== 'GET' || !empty($_SERVER['QUERY_STRING']) || http_response_code() !== 200 || !did_action('template_redirect')
			|| (defined('DONOTCACHEPAGE') && DONOTCACHEPAGE) || is_admin() || is_user_logged_in() || is_search() || is_404() || is_preview() || post_password_required()) {
			return;
		}
		$html = false;
		foreach (headers_list() as $line) {
			$name = strtolower(trim(strtok($line, ':')));
			if (in_array($name, array('set-cookie', 'cache-control', 'expires', 'pragma', 'x-accel-expires', 'location'), true)) {
				return; // the website itself decided
			}
			if ($name === 'content-type') {
				$html = stripos($line, 'text/html') !== false;
			}
		}
		// Security codes work for at least half of nonce_life. Leave more than an hour
		// for a stored page that is renewed late.
		$keep = min(self::KEEP, (int) (apply_filters('nonce_life', DAY_IN_SECONDS, -1) / 2) - 5400);
		if ($html && $keep > 60 && self::listens()) {
			header('X-Accel-Expires: ' . $keep);
		}
	}

	// ---- What changed ----

	public static function everything() {
		self::$all = true;
	}

	// Customers of a shop change their account often, and it is on no page.
	public static function author($id) {
		if (user_can($id, 'edit_posts')) {
			self::$all = true;
		}
	}

	private static function shown($id) {
		$post = get_post($id);
		return $post && $post->post_status === 'publish' && is_post_type_viewable($post->post_type) ? $post : null;
	}

	public static function before($id) {
		if (!self::$all && self::shown($id)) {
			self::addPost($id); // its address before the change
			self::$posts[$id] = true;
		}
	}

	public static function gone($id) {
		if (self::shown($id)) {
			self::$all = true;
		}
	}

	public static function status($new, $old, $post) {
		if ($new !== 'publish' && $old !== 'publish') {
			return;
		}
		if (in_array($post->post_type, array('wp_template', 'wp_template_part', 'wp_navigation', 'wp_block', 'wp_global_styles', 'custom_css', 'nav_menu_item'), true)) {
			self::$all = true;
		} elseif (is_post_type_viewable($post->post_type)) {
			if ($new !== $old) {
				self::$all = true; // lists, menus and "latest posts" can be on any page
			}
			self::$posts[$post->ID] = true;
		}
	}

	// A title, address or summary can be on other pages too.
	public static function updated($id, $after, $before) {
		if ($after->post_status !== 'publish' || !is_post_type_viewable($after->post_type)) {
			return;
		}
		foreach (array('post_title', 'post_name', 'post_excerpt', 'post_parent', 'post_author', 'post_date', 'menu_order', 'post_password') as $field) {
			if ($after->$field != $before->$field) {
				self::$all = true;
			}
		}
	}

	public static function terms($id, $terms, $new, $taxonomy, $append, $old) {
		if (array_diff($new, $old) || (!$append && array_diff($old, $new))) {
			if (self::shown($id)) {
				self::$all = true;
			}
		}
	}

	public static function meta($meta, $id, $key) {
		if ($key === '_thumbnail_id' && self::shown($id)) {
			self::$all = true; // lists show the picture too
		} elseif (strpos($key, '_edit_') !== 0 && $key !== '_pingme' && $key !== '_encloseme' && self::person('edit_posts') && self::shown($id)) {
			self::$posts[$id] = true;
		}
	}

	public static function product($product) {
		$id = is_object($product) && method_exists($product, 'get_id') ? $product->get_id() : (int) $product;
		if (get_post_type($id) === 'product_variation') {
			$id = wp_get_post_parent_id($id);
		}
		if ($id && self::shown($id)) {
			self::$posts[$id] = true;
		}
	}

	public static function comment($id) {
		$comment = get_comment($id);
		if ($comment && $comment->comment_approved === '1') {
			self::commented($comment);
		}
	}

	public static function commentStatus($new, $old, $comment) {
		if ($new === 'approved' || $old === 'approved') {
			self::commented($comment);
		}
	}

	private static function commented($comment) {
		self::$posts[(int) $comment->comment_post_ID] = true;
		if (is_active_widget(false, false, 'recent-comments')) {
			self::$all = true;
		}
	}

	// Nearly every plugin keeps its settings in options. Those that a person with
	// the right to change settings saves can show on any page.
	public static function option($name) {
		if (!preg_match('/^(_transient|_site_transient|cron$|rewrite_rules$|recently_|auto_|action_scheduler|hostq_|auth_|nonce_|user_count)|_lock$|_log$/', $name) && self::person('manage_options')) {
			self::$all = true;
		}
	}

	private static function person($right) {
		if (defined('WP_CLI') && WP_CLI) {
			return true;
		}
		return ($_SERVER['REQUEST_METHOD'] ?? '') === 'POST' && ($_POST['action'] ?? '') !== 'heartbeat' && did_action('init') && !wp_doing_cron() && current_user_can($right);
	}

	// Files of the theme can change without WordPress, for example over SFTP. hostQ
	// opens wp-cron.php every five minutes; that is when this looks.
	public static function themeFiles() {
		if (!wp_doing_cron()) {
			return;
		}
		$seen = '';
		foreach (array_unique(array(get_stylesheet_directory(), get_template_directory())) as $dir) {
			$count = $newest = 0;
			try {
				foreach (new RecursiveIteratorIterator(new RecursiveDirectoryIterator($dir, FilesystemIterator::SKIP_DOTS)) as $file) {
					if (++$count > 3000) {
						break;
					}
					if (preg_match('/\.(php|html|css|js|json)$/i', $file->getFilename())) {
						$newest = max($newest, $file->getMTime());
					}
				}
			} catch (Exception $e) {
				continue;
			}
			$seen .= $dir . ':' . $count . ':' . $newest . ';';
		}
		$seen = md5($seen);
		$was = get_option('hostq_theme_files');
		if ($was !== $seen) {
			update_option('hostq_theme_files', $seen, false);
			if ($was) {
				self::$all = true;
			}
		}
	}

	// ---- Tell hostQ ----

	private static function add($url) {
		$path = is_string($url) ? wp_parse_url($url, PHP_URL_PATH) : '';
		if ($path === null || $path === false || $path === '') {
			$path = '/';
		}
		if (is_string($url) && $url !== '' && !preg_match('/[\s]/', $path)) {
			self::$paths[$path] = true;
		}
	}

	private static function addPost($id) {
		$post = get_post($id);
		if (!$post) {
			return;
		}
		self::add(get_permalink($post));
		self::add(home_url('/'));
		self::add(get_author_posts_url($post->post_author));
		self::add(get_post_type_archive_link($post->post_type));
		foreach (get_object_taxonomies($post->post_type) as $taxonomy) {
			$terms = is_taxonomy_viewable($taxonomy) ? get_the_terms($post, $taxonomy) : array();
			foreach (is_array($terms) ? $terms : array() as $term) {
				self::add(get_term_link($term));
				foreach (get_ancestors($term->term_id, $taxonomy, 'taxonomy') as $parent) {
					self::add(get_term_link($parent, $taxonomy));
				}
			}
		}
		if ($post->post_type === 'post') {
			$day = explode('-', substr($post->post_date, 0, 10));
			self::add(get_year_link($day[0]));
			self::add(get_month_link($day[0], $day[1]));
			self::add(get_day_link($day[0], $day[1], $day[2]));
		}
	}

	public static function tell() {
		if (!self::$all && !self::$button) {
			foreach (array_keys(self::$posts) as $id) {
				self::addPost($id);
			}
		}
		$lines = self::$button ? array('button') : (self::$all || count(self::$paths) > 200 ? array('all') : array_keys(self::$paths));
		if (!$lines || !@is_dir(self::DIR)) {
			return true;
		}
		$file = self::DIR . '/' . uniqid('', true);
		return @file_put_contents($file . '.tmp', implode("\n", $lines) . "\n") !== false && @rename($file . '.tmp', $file . '.go');
	}

	// ---- The button ----

	private static function mayClear() {
		return current_user_can('manage_options') || current_user_can('edit_others_posts');
	}

	public static function bar($bar) {
		if (self::mayClear()) {
			$bar->add_node(array('id' => 'hostq-clear', 'title' => 'Clear cache', 'href' => wp_nonce_url(admin_url('admin-post.php?action=hostq_clear'), 'hostq_clear'),
				'meta' => array('title' => 'Visitors get new copies of all pages within a few seconds')));
		}
	}

	public static function clear() {
		if (!self::mayClear()) {
			wp_die('Your account cannot do this.', 403);
		}
		check_admin_referer('hostq_clear');
		self::$button = true;
		$ok = self::listens() && self::tell();
		self::$button = false;
		$back = wp_get_referer();
		$back = $back ? $back : admin_url();
		if (strpos($back, admin_url()) === 0) {
			$back = add_query_arg('hostq', $ok ? 'cleared' : 'silent', $back);
		}
		wp_safe_redirect($back);
		exit;
	}

	public static function notice() {
		$said = $_GET['hostq'] ?? '';
		if ($said === 'cleared') {
			echo '<div class="notice notice-success is-dismissible"><p>Cache cleared. Visitors get new copies of all pages within a few seconds.</p></div>';
		} elseif ($said === 'silent') {
			echo '<div class="notice notice-error is-dismissible"><p>hostQ did not answer, so the cache was not cleared. Clear it in hostQ under Caching.</p></div>';
		}
	}
}

HostQ_Page_Cache::start();
