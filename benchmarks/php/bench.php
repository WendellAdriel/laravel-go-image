<?php

/**
 * Times the operations of ../main.go with Intervention Image and GD, and
 * prints each operation's median time in milliseconds as JSON.
 *
 * Usage: php bench.php <inputs>
 */

declare(strict_types=1);

require __DIR__.'/vendor/autoload.php';

use Intervention\Image\Alignment;
use Intervention\Image\Direction;
use Intervention\Image\Drivers\Gd\Driver;
use Intervention\Image\Geometry\Factories\EllipseFactory;
use Intervention\Image\Geometry\Factories\RectangleFactory;
use Intervention\Image\ImageManager;
use Intervention\Image\Interfaces\ImageInterface;
use Intervention\Image\Typography\FontFactory;

$dir = $argv[1] ?? throw new InvalidArgumentException('Pass the inputs directory.');
$manager = new ImageManager(new Driver);
$jpeg = file_get_contents($dir.'/photo.jpg');
$png = file_get_contents($dir.'/photo.png');
$photo = $manager->decode($jpeg);
$logo = $manager->decodePath($dir.'/logo.png');
$font = $dir.'/font.ttf';

$modify = fn (callable $change): callable => fn () => $change(clone $photo);
$encode = fn (string $format): callable => fn () => (string) $photo->encodeUsingFormat(\Intervention\Image\Format::create($format), quality: 75);

$operations = [
    'decode JPEG' => fn () => $manager->decode($jpeg),
    'decode PNG' => fn () => $manager->decode($png),
    'encode JPEG' => $encode('jpeg'),
    'encode PNG' => $encode('png'),
    'encode WebP' => $encode('webp'),
    'encode GIF' => $encode('gif'),
    'thumbnail' => fn () => (string) $manager->decode($jpeg)->cover(300, 300)->encodeUsingFormat(\Intervention\Image\Format::JPEG, quality: 75),
    'scale' => $modify(fn (ImageInterface $image) => $image->scale(width: 800)),
    'cover' => $modify(fn (ImageInterface $image) => $image->cover(300, 300)),
    'contain' => $modify(fn (ImageInterface $image) => $image->contain(800, 800)),
    'crop' => $modify(fn (ImageInterface $image) => $image->crop(800, 600, alignment: Alignment::CENTER)),
    'rotate 90°' => $modify(fn (ImageInterface $image) => $image->rotate(90)),
    'rotate 45°' => $modify(fn (ImageInterface $image) => $image->rotate(45)),
    'flip' => $modify(fn (ImageInterface $image) => $image->flip(Direction::HORIZONTAL)),
    'grayscale' => $modify(fn (ImageInterface $image) => $image->grayscale()),
    'brightness' => $modify(fn (ImageInterface $image) => $image->brightness(20)),
    'contrast' => $modify(fn (ImageInterface $image) => $image->contrast(20)),
    'gamma' => $modify(fn (ImageInterface $image) => $image->gamma(1.5)),
    'colorize' => $modify(fn (ImageInterface $image) => $image->colorize(20, 0, 0)),
    'invert' => $modify(fn (ImageInterface $image) => $image->invert()),
    'blur' => $modify(fn (ImageInterface $image) => $image->blur(5)),
    'sharpen' => $modify(fn (ImageInterface $image) => $image->sharpen(10)),
    'pixelate' => $modify(fn (ImageInterface $image) => $image->pixelate(12)),
    'reduce colors' => $modify(fn (ImageInterface $image) => $image->reduceColors(64)),
    'insert' => $modify(fn (ImageInterface $image) => $image->insert($logo, 20, 20, Alignment::BOTTOM_RIGHT)),
    'draw shapes' => $modify(fn (ImageInterface $image) => $image
        ->drawRectangle(fn (RectangleFactory $r) => $r->at(100, 100)->size(600, 300)->background('#ff2d2080')->border('fff', 4))
        ->drawEllipse(fn (EllipseFactory $e) => $e->at(1200, 500)->size(500, 300)->background('#22c55e'))),
    'text' => $modify(fn (ImageInterface $image) => $image->text('Laravel Go Image', 960, 540, fn (FontFactory $f) => $f
        ->file($font)->size(64)->color('fff')->align('center', 'center'))),
];

/**
 * Runs $operation once to warm up, then until it has run for a second or
 * 50 times, at least 5, and returns the median in milliseconds.
 */
function measure(callable $operation): float
{
    $operation();
    $times = [];
    $started = hrtime(true);
    while (count($times) < 5 || (count($times) < 50 && hrtime(true) - $started < 1e9)) {
        $start = hrtime(true);
        $operation();
        $times[] = (hrtime(true) - $start) / 1e6;
    }
    sort($times);

    return $times[intdiv(count($times), 2)];
}

$results = [];
foreach ($operations as $name => $operation) {
    $results[$name] = measure($operation);
    fprintf(STDERR, "%-14s %8.2f ms\n", $name, $results[$name]);
}

echo json_encode($results, JSON_UNESCAPED_UNICODE), PHP_EOL;
