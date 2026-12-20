<?php
declare(strict_types=1);

namespace OCA\FtpBridge\Settings;

use OCA\FtpBridge\Service\Policy;
use OCP\AppFramework\Http\TemplateResponse;
use OCP\Settings\ISettings;

final class Personal implements ISettings {
    public function __construct(private Policy $policy) {}

    public function getForm(): TemplateResponse {
        return new TemplateResponse(Policy::APP, 'settings', [
            'role' => 'personal',
            'state' => $this->policy->personal(),
        ], '');
    }

    public function getSection(): string {
        return 'security';
    }

    public function getPriority(): int {
        return 75;
    }
}
