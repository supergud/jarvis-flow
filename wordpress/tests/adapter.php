<?php
// Isolated hook and storage fixture. No real WordPress site or credentials.
define('ABSPATH', __DIR__);
define('OBJECT', 'OBJECT');
class WooCommerce {}
class WP_Error { public function __construct(...$args) {} }
class WP_REST_Request {
    public function __construct(public array $data) {}
    public function get_json_params() { return $this->data; }
}
function add_action($name, $callback) { $GLOBALS['hooks'][$name]=$callback; }
function add_filter($name, $callback) { add_action($name, $callback); }
function is_ssl() { return true; }
function is_multisite() { return false; }
function is_admin() { return false; }
function current_user_can($cap, ...$args) { return $GLOBALS['authorized'] ?? false; }
function rest_get_authenticated_app_password() { return 'fixture'; }
function home_url($path) { return 'https://shop.example.org'.$path; }
function wp_parse_url($url,$part) { return parse_url($url,$part); }
function get_post_field($name,$id,$context) { return $name==='post_name' ? 'nuts' : ''; }
function get_post_type($id) { return 'product'; }
function get_post_status($id) { return 'publish'; }
function get_permalink($id) { return home_url('/?product=nuts'); }
function get_option($name) { return ''; }
function get_page_by_path(...$args) { return null; }
function wp_json_encode($v) { return json_encode($v); }
function check($value) { if (!$value) throw new RuntimeException('check failed'); }
$wpdb=new class {
    public $options='options';
    public $stored;
    public function prepare(...$args) { return $args; }
    public function get_var($query) { return $this->stored; }
    public function query($query) {
        if (str_starts_with($query[0],'INSERT') && !$this->stored) { $this->stored=$query[2]; return 1; }
        if (str_starts_with($query[0],'DELETE') && $this->stored===$query[2]) { $this->stored=null; return 1; }
        return 0;
    }
};
require __DIR__.'/../jarvis-product-urls/jarvis-product-urls.php';
use function JarvisFlow\ProductURLs\change;
use function JarvisFlow\ProductURLs\allowed;
check(!allowed());
$authorized=true;
check(allowed());
$request=new WP_REST_Request(['action'=>'apply','token'=>str_repeat('a',24),'products'=>[57=>'wrong']]);
if (($argv[1] ?? '')==='apply') {
    check(change($request) instanceof WP_Error);
    $request->data['products'][57]='nuts';
    check(change($request)['action']==='apply' && $wpdb->stored);
    check(change($request) instanceof WP_Error);
} else {
    $wpdb->stored=json_encode(['token'=>str_repeat('a',24),'products'=>[57=>'nuts']]);
    $_SERVER['REQUEST_METHOD']='GET';
    $_SERVER['REQUEST_URI']='/product/nuts/';
    check($hooks['request']([])===['post_type'=>'product','p'=>57]);
    check($hooks['post_type_link']('old',(object)['post_type'=>'product','ID'=>57],false,false)===home_url('/product/nuts/'));
    $request->data['action']='restore';
    check(change($request) instanceof WP_Error);
    $request->data['products'][57]='nuts';
    check(change($request)['action']==='restore' && !$wpdb->stored);
}
echo "PASS\n";
