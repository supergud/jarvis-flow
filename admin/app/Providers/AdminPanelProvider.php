<?php

namespace App\Providers;

use App\Filament\Pages\Activity;
use App\Filament\Pages\AccessCenter;
use App\Filament\Pages\Isolation;
use App\Filament\Pages\Memory;
use App\Filament\Pages\McpProjects;
use App\Filament\Pages\Overview;
use App\Filament\Pages\Projects;
use Filament\Http\Middleware\Authenticate;
use Filament\Http\Middleware\AuthenticateSession;
use Filament\Http\Middleware\DisableBladeIconComponents;
use Filament\Http\Middleware\DispatchServingFilamentEvent;
use Filament\Panel;
use Filament\PanelProvider;
use Filament\Support\Colors\Color;
use Illuminate\Cookie\Middleware\AddQueuedCookiesToResponse;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Foundation\Http\Middleware\ValidateCsrfToken;
use Illuminate\Routing\Middleware\SubstituteBindings;
use Illuminate\Session\Middleware\StartSession;
use Illuminate\View\Middleware\ShareErrorsFromSession;

class AdminPanelProvider extends PanelProvider
{
    public function panel(Panel $panel): Panel
    {
        return $panel->default()->id('admin')->path('admin')->login()->profile()
            ->multiFactorAuthentication([
                \Filament\Auth\MultiFactor\App\AppAuthentication::make()->brandName('JARVIS Flow')->recoverable(),
            ], isRequired: (bool) config('jarvis.require_mfa'))
            ->brandName('JARVIS Flow')
            ->colors(['primary' => Color::Teal])
            ->pages([Overview::class, Projects::class, McpProjects::class, AccessCenter::class, Isolation::class, Memory::class, Activity::class])
            ->middleware([
                EncryptCookies::class, AddQueuedCookiesToResponse::class, StartSession::class,
                AuthenticateSession::class, ShareErrorsFromSession::class, ValidateCsrfToken::class,
                SubstituteBindings::class, DisableBladeIconComponents::class,
                DispatchServingFilamentEvent::class,
            ])
            ->authMiddleware([Authenticate::class]);
    }
}
