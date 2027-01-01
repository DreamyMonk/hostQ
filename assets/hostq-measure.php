<?php
/*
Plugin Name: hostQ measures
Description: hostQ puts this file here for some seconds to see which plugins take time, and then removes it. It can be deleted.
Version: 1
License: AGPL-3.0-or-later
*/

// It only answers hostQ, and not for longer than two minutes. Visitors notice nothing.
if (!defined('ABSPATH') || time() > {{UNTIL}} || empty($_SERVER['HTTP_X_HOSTQ_MEASURE']) || !is_string($_SERVER['HTTP_X_HOSTQ_MEASURE'])
	|| !hash_equals('{{TOKEN}}', $_SERVER['HTTP_X_HOSTQ_MEASURE'])) {
	return;
}

final class HostQ_Measure {
	private static $start, $last, $dirs;
	private static $stack = array();
	private static $time = array();
	private static $count = array();
	private static $seen = array();

	public static function start() {
		self::$start = isset($_SERVER['REQUEST_TIME_FLOAT']) ? (float) $_SERVER['REQUEST_TIME_FLOAT'] : microtime(true);
		self::$last = microtime(true);
		self::$dirs = array_unique(array(wp_normalize_path(WP_PLUGIN_DIR), wp_normalize_path((string) realpath(WP_PLUGIN_DIR))));
		defined('DONOTCACHEPAGE') || define('DONOTCACHEPAGE', true);
		ob_start(array(__CLASS__, 'answer'));
		add_action('muplugins_loaded', array(__CLASS__, 'mark'), PHP_INT_MAX);
		add_action('plugin_loaded', array(__CLASS__, 'loaded'), PHP_INT_MAX);
		add_action('all', array(__CLASS__, 'wrap'));
	}

	public static function mark() {
		self::$last = microtime(true);
	}

	// The time since the plugin before this one.
	public static function loaded($file) {
		$now = microtime(true);
		self::add(self::owner($file), $now - self::$last);
		self::$last = $now;
	}

	private static function add($name, $seconds) {
		self::$time[$name] = (isset(self::$time[$name]) ? self::$time[$name] : 0) + $seconds;
	}

	private static function owner($file) {
		$file = wp_normalize_path((string) $file);
		foreach (self::$dirs as $dir) {
			if ('' !== $dir && 0 === strpos($file, $dir . '/')) {
				$parts = explode('/', substr($file, strlen($dir) + 1));
				return count($parts) > 1 ? $parts[0] : basename($parts[0], '.php');
			}
		}
		return '';
	}

	private static function fileOf($call) {
		try {
			if (is_string($call) && strpos($call, '::')) {
				$call = explode('::', $call, 2);
			}
			if (is_array($call) && 2 === count($call)) {
				$r = method_exists($call[0], $call[1]) ? new ReflectionMethod($call[0], $call[1]) : new ReflectionClass($call[0]);
			} elseif (is_object($call) && !($call instanceof Closure)) {
				$r = new ReflectionMethod($call, '__invoke');
			} else {
				$r = new ReflectionFunction($call);
			}
			return (string) $r->getFileName();
		} catch (Throwable $e) {
			return '';
		}
	}

	// Runs before every hook, and puts a clock around what belongs to plugins.
	public static function wrap($hook) {
		global $wp_filter;
		if (!is_string($hook) || !isset($wp_filter[$hook]) || !($wp_filter[$hook] instanceof WP_Hook)) {
			return;
		}
		$n = 0;
		foreach ($wp_filter[$hook]->callbacks as $list) {
			$n += count($list);
		}
		if (isset(self::$count[$hook]) && self::$count[$hook] === $n) {
			return;
		}
		self::$count[$hook] = $n;
		foreach ($wp_filter[$hook]->callbacks as $when => $list) {
			foreach ($list as $id => $entry) {
				if (isset(self::$seen[$hook][$when][$id])) {
					continue;
				}
				self::$seen[$hook][$when][$id] = true;
				$name = self::owner(self::fileOf($entry['function']));
				if ('' !== $name) {
					$wp_filter[$hook]->callbacks[$when][$id]['function'] = self::timed($entry['function'], $name);
				}
			}
		}
	}

	private static function timed($call, $name) {
		return function () use ($call, $name) {
			$args = func_get_args();
			HostQ_Measure::enter($name);
			try {
				return call_user_func_array($call, $args);
			} finally {
				HostQ_Measure::leave();
			}
		};
	}

	public static function enter($name) {
		self::$stack[] = array($name, microtime(true), 0);
	}

	// What another plugin did meanwhile is not counted twice.
	public static function leave() {
		list($name, $since, $others) = array_pop(self::$stack);
		$took = microtime(true) - $since;
		self::add($name, $took - $others);
		if (self::$stack) {
			self::$stack[count(self::$stack) - 1][2] += $took;
		}
	}

	// hostQ gets the numbers instead of the page.
	public static function answer($page, $phase) {
		global $wpdb;
		if (!($phase & PHP_OUTPUT_HANDLER_FINAL)) {
			return '';
		}
		unset(self::$time['']);
		$list = array();
		foreach (self::$time as $name => $seconds) {
			$list[] = array('name' => (string) $name, 'ms' => round($seconds * 1000, 1));
		}
		return 'HOSTQ-MEASURE' . json_encode(array(
			'ms' => round((microtime(true) - self::$start) * 1000, 1),
			'queries' => isset($wpdb->num_queries) ? (int) $wpdb->num_queries : 0,
			'plugins' => $list,
		));
	}
}

HostQ_Measure::start();
