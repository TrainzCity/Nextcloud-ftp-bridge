<?php
declare(strict_types=1);

namespace OCA\FtpBridge\Settings;

use OCA\FtpBridge\Service\Policy;
use OCP\AppFramework\Http\TemplateResponse;
use OCP\Settings\ISettings;

final class Admin implements ISettings {
    public function __construct(private Policy $policy) {}

    public function getForm(): TemplateResponse {
        return new TemplateResponse(Policy::APP, 'settings', [
            'role' => 'admin',
            'state' => $this->policy->server(),
        ], '');
    }

    public function getSection(): string {
        return 'security';
    }

    public function getPriority(): int {
        return 75;
    }
}
