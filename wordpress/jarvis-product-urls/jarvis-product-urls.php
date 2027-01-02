<?php
/**
 * Plugin Name: JARVIS Flow Product URLs
 * Description: Reversible, approved product routes for plain WooCommerce links on single sites.
 * Version: 0.12.0
 * Requires PHP: 8.1
 */

namespace JarvisFlow\ProductURLs;

defined('ABSPATH') || exit;

const OPTION = 'jarvis_flow_url_map_v1';

function current_mapping(): array
{
    global $wpdb;
    static $mapping;
    if ($mapping === null) {
        $raw = $wpdb->get_var($wpdb->prepare("SELECT option_value FROM {$wpdb->options} WHERE option_name=%s", OPTION));
        $mapping = json_decode((string) $raw, true) ?: [];
    }
    return $mapping;
}

function allowed(): bool
{
    return is_ssl() && !is_multisite() && current_user_can('jarvis_publish_urls')
        && function_exists('rest_get_authenticated_app_password') && rest_get_authenticated_app_password();
}

function target(string $slug): string
{
    return home_url('/product/'.rawurlencode($slug).'/');
}

function conflict(): \WP_Error
{
    return new \WP_Error('jf_conflict', 'URL mapping conflicts with current state.', ['status' => 409]);
}

function change(\WP_REST_Request $request)
{
    global $wpdb;
    $data = $request->get_json_params();
    $products = $data['products'] ?? null;
    $token = $data['token'] ?? null;
    $action = $data['action'] ?? null;
    if (!is_string($token) || !preg_match('/^[a-zA-Z0-9_-]{20,64}$/D', $token)
        || !is_array($products) || !$products || count($products) > 500
        || !in_array($action, ['apply', 'restore'], true)) {
        return conflict();
    }
    $active = current_mapping();
    $reply = ['token' => $token, 'action' => $action];
    if ($action === 'restore') {
        if (!$active) {
            return $reply;
        }
        if ($active !== ['token' => $token, 'products' => $products]) {
            return conflict();
        }
        $deleted = $wpdb->query($wpdb->prepare(
            "DELETE FROM {$wpdb->options} WHERE option_name=%s AND BINARY option_value=%s",
            OPTION, wp_json_encode($active)
        ));
        return $deleted === 1 ? $reply : conflict();
    }
    if ($active || get_option('permalink_structure') !== '' || !class_exists('WooCommerce')
        || trim((string) wp_parse_url(home_url('/'), PHP_URL_PATH), '/') !== ''
        || !str_starts_with(home_url('/'), 'https://')) {
        return conflict();
    }
    $seen = [];
    foreach ($products as $id => $slug) {
        if (!is_int($id) || $id < 1 || !is_string($slug)
            || !preg_match('/^[\p{L}\p{M}\p{N}_（）-]{1,160}$/uD', $slug)
            || isset($seen[strtolower($slug)]) || get_post_type($id) !== 'product'
            || get_post_status($id) !== 'publish' || !current_user_can('edit_post', $id)
            || get_post_field('post_password', $id, 'raw') !== ''
            || rawurldecode((string) get_post_field('post_name', $id, 'raw')) !== $slug
            || rawurldecode((string) get_permalink($id)) !== home_url('/?product='.$slug)
            || get_page_by_path('product/'.$slug, OBJECT, ['page', 'attachment'])) {
            return conflict();
        }
        $seen[strtolower($slug)] = true;
    }
    // One batch, one atomic insert. Never replace someone else's active mapping.
    $snapshot = wp_json_encode(['token' => $token, 'products' => $products]);
    $inserted = $wpdb->query($wpdb->prepare(
        "INSERT IGNORE INTO {$wpdb->options} (option_name,option_value,autoload) VALUES (%s,%s,'no')",
        OPTION, $snapshot
    ));
    return $inserted === 1 ? $reply : conflict();
}

add_action('rest_api_init', static function () {
    register_rest_route('jarvis-flow/v1', '/product-urls', [
        'methods' => 'POST',
        'callback' => __NAMESPACE__.'\change',
        'permission_callback' => __NAMESPACE__.'\allowed',
    ]);
});

function live_slug(int $id): ?string
{
    $slug = current_mapping()['products'][$id] ?? null;
    if ($slug === null || get_post_type($id) !== 'product' || get_post_status($id) !== 'publish'
        || rawurldecode((string) get_post_field('post_name', $id, 'raw')) !== $slug) {
        return null;
    }
    return $slug;
}

add_filter('post_type_link', static function ($url, $post, $leavename, $sample) {
    if (!$sample && !$leavename && $post->post_type === 'product' && ($slug = live_slug($post->ID))) {
        return target($slug);
    }
    return $url;
}, 99, 4);

add_filter('request', static function ($vars) {
    $path = wp_parse_url($_SERVER['REQUEST_URI'] ?? '', PHP_URL_PATH);
    if (is_admin() || !in_array($_SERVER['REQUEST_METHOD'] ?? '', ['GET','HEAD'], true)
        || !is_string($path) || !preg_match('~^/product/([^/]+)/$~D', $path, $m)
        || isset($vars['rest_route'])) {
        return $vars;
    }
    $slug = rawurldecode($m[1]);
    $id = array_search($slug, current_mapping()['products'] ?? [], true);
    if ($id && live_slug($id) === $slug) {
        return ['post_type' => 'product', 'p' => (int) $id];
    }
    return $vars;
}, 99);

add_action('template_redirect', static function () {
    if (!is_singular('product') || !in_array($_SERVER['REQUEST_METHOD'] ?? '', ['GET','HEAD'], true)
        || wp_parse_url($_SERVER['REQUEST_URI'] ?? '', PHP_URL_PATH) !== '/'
        || count($_GET) !== 1 || !isset($_GET['product']) || !is_string($_GET['product'])) {
        return;
    }
    $slug = live_slug(get_queried_object_id());
    if ($slug && wp_unslash($_GET['product']) === $slug) {
        nocache_headers();
        if (wp_safe_redirect(target($slug), 301, 'JARVIS Flow')) {
            exit;
        }
    }
}, 1);
