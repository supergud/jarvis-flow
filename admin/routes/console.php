<?php

use App\Models\User;
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\Validator;

Artisan::command('jarvis:admin {email}', function () {
    $email = strtolower(trim($this->argument('email')));
    $password = $this->secret('管理員密碼（至少 12 個字元）');
    $validator = Validator::make(compact('email', 'password'), [
        'email' => 'required|email|unique:users,email',
        'password' => 'required|string|min:12|max:72',
    ]);
    if ($validator->fails()) {
        $this->error($validator->errors()->first());

        return 1;
    }
    $user = new User();
    $user->name = explode('@', $email)[0];
    $user->email = $email;
    $user->password = $password;
    $user->is_admin = true;
    $user->save();
    $this->info('已建立管理員。');
});
